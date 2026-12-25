package tariff

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/truck-delivery/platform/internal/domain/entity"
)

// фейковое хранилище: общий тариф на тент и конкретный на Ташкент→Москва
type fakeRepo struct{ list []*entity.Tariff }

func (f *fakeRepo) GetByRoute(_ context.Context, from, to string, v entity.VehicleType) (*entity.Tariff, error) {
	for _, t := range f.list {
		if t.FromRegion == from && t.ToRegion == to && t.VehicleType == v && t.IsActive {
			return t, nil
		}
	}
	return nil, errors.New("not found")
}

func TestCalculateUsesDistanceAndFallback(t *testing.T) {
	repo := &fakeRepo{list: []*entity.Tariff{
		{ID: uuid.New(), VehicleType: "closed", BasePriceUZS: 700_000, PricePerKmUZS: 8_000, IsActive: true},
		{ID: uuid.New(), FromRegion: "Ташкент", ToRegion: "Москва", VehicleType: "closed", BasePriceUZS: 2_000_000, PricePerKmUZS: 7_000, IsActive: true},
	}}
	uc := &tariffUseCase{tariffRepo: repoAdapter{repo}}
	ctx := context.Background()

	sam, _ := uc.Calculate(ctx, CalcInput{FromRegion: "Ташкент", ToRegion: "Самарканд", VehicleType: "closed", WeightKg: 20_000})
	msk, _ := uc.Calculate(ctx, CalcInput{FromRegion: "Ташкент", ToRegion: "Москва", VehicleType: "closed", WeightKg: 20_000})
	if sam.DistanceKm < 250 || sam.DistanceKm > 450 {
		t.Fatalf("Ташкент→Самарканд: ждали ~340 км, получили %.0f", sam.DistanceKm)
	}
	if sam.BasePriceUZS != 700_000 {
		t.Fatalf("общий тариф не подхватился: база %.0f", sam.BasePriceUZS)
	}
	if msk.BasePriceUZS != 2_000_000 {
		t.Fatalf("тариф маршрута должен быть важнее общего: база %.0f", msk.BasePriceUZS)
	}
	if msk.TotalUZS <= sam.TotalUZS*3 {
		t.Fatalf("Москва должна стоить заметно дороже Самарканда: %.0f против %.0f", msk.TotalUZS, sam.TotalUZS)
	}
	if sam.WeightSurcharge != 700_000*0.05*4 {
		t.Fatalf("надбавка за 20 т: ждали 4×5%% базы, получили %.0f", sam.WeightSurcharge)
	}
	q, err := uc.Quote(ctx, []string{"Бухара", "Навои", "Ташкент"}, "closed", 20_000)
	if err != nil || q <= 0 {
		t.Fatalf("Quote через остановку: %v %v", q, err)
	}
	if _, err := uc.Quote(ctx, []string{"Нигде", "Никуда"}, "closed", 0); err == nil {
		t.Fatal("неизвестные области должны давать ошибку, а не нулевую цену")
	}
}

// Пока админ не завёл тарифы, цена берётся из ориентиров по типу кузова:
// разные машины стоят по-разному, а уровень близок к ценам в объявлениях.
func TestDefaultRatesDependOnVehicleAndMatchMarket(t *testing.T) {
	uc := &tariffUseCase{tariffRepo: repoAdapter{&fakeRepo{}}}
	ctx := context.Background()
	total := func(from, to string, v entity.VehicleType, kg float64) float64 {
		r, err := uc.Calculate(ctx, CalcInput{FromRegion: from, ToRegion: to, VehicleType: v, WeightKg: kg})
		if err != nil {
			t.Fatalf("%s→%s %s: %v", from, to, v, err)
		}
		return r.TotalUZS
	}

	// Чем крупнее машина, тем дороже один и тот же рейс.
	order := []entity.VehicleType{entity.VehicleTypeLabo, entity.VehicleTypeGazelle, entity.VehicleTypeIsuzu5, entity.VehicleTypeIsuzu10, entity.VehicleTypeShacman, entity.VehicleTypeClosed, entity.VehicleTypeRefrigerator}
	prev := 0.0
	for _, v := range order {
		p := total("Ташкент", "Самарканд", v, 0)
		if p <= prev {
			t.Fatalf("%s должен стоить дороже предыдущего кузова: %.0f против %.0f", v, p, prev)
		}
		prev = p
	}

	// Сверка с рынком: цены из объявлений о грузах, допуск ±35 %.
	market := []struct {
		from, to string
		v        entity.VehicleType
		kg, want float64
	}{
		{"Ташкент", "Джизак", entity.VehicleTypeOpen, 24_000, 4_500_000},
		{"Ташкент", "Навои", entity.VehicleTypeOpen, 24_000, 10_000_000},
		{"Ташкент", "Хорезм", entity.VehicleTypeOpen, 24_000, 16_600_000},
		{"Джизак", "Хорезм", entity.VehicleTypeOpen, 25_000, 12_000_000},
		{"Ташкент", "Кашкадарья", entity.VehicleTypeOpen, 17_000, 10_500_000},
		{"Фергана", "Самарканд", entity.VehicleTypeIsuzu5, 6_500, 4_000_000},
		{"Ташкент", "Кашкадарья", entity.VehicleTypeShacman, 0, 7_000_000},
	}
	for _, m := range market {
		got := total(m.from, m.to, m.v, m.kg)
		if got < m.want*0.65 || got > m.want*1.35 {
			t.Errorf("%s→%s %s: расчёт %.0f, в объявлениях около %.0f", m.from, m.to, m.v, got, m.want)
		}
	}
}

// За границу — дороже, чем такое же расстояние внутри страны; груз тяжелее кузова помечается.
func TestAbroadAndCapacity(t *testing.T) {
	uc := &tariffUseCase{tariffRepo: repoAdapter{&fakeRepo{}}}
	ctx := context.Background()
	shym, _ := uc.Calculate(ctx, CalcInput{FromRegion: "Ташкент", ToRegion: "Шымкент", VehicleType: entity.VehicleTypeClosed, WeightKg: 20_000})
	if !shym.International || shym.BorderUZS <= 0 {
		t.Fatalf("Ташкент→Шымкент — маршрут за границу: %+v", shym)
	}
	// Объявления: около 500 $ (примерно 6 млн сум) за этот рейс.
	if shym.TotalUZS < 4_500_000 || shym.TotalUZS > 8_000_000 {
		t.Fatalf("Ташкент→Шымкент, тент 20 т: расчёт %.0f, на рынке около 6 млн", shym.TotalUZS)
	}
	if d := shym.TotalUZS - (shym.BasePriceUZS + shym.DistancePriceUZS + shym.WeightSurcharge); d > 500 || d < -500 {
		t.Fatalf("строки расчёта расходятся с итогом на %.0f", d)
	}
	dom, _ := uc.Calculate(ctx, CalcInput{FromRegion: "Ташкент", ToRegion: "Ташкентская область", VehicleType: entity.VehicleTypeClosed, WeightKg: 20_000, DistanceKm: shym.DistanceKm})
	if dom.International || dom.BorderUZS != 0 || dom.TotalUZS >= shym.TotalUZS {
		t.Fatalf("внутри страны надбавки за границу нет: %+v против %+v", dom, shym)
	}
	labo, _ := uc.Calculate(ctx, CalcInput{FromRegion: "Ташкент", ToRegion: "Самарканд", VehicleType: entity.VehicleTypeLabo, WeightKg: 20_000})
	if !labo.OverCapacity || labo.CapacityKg != 700 {
		t.Fatalf("20 т в Лабо: груз тяжелее кузова: %+v", labo)
	}
	tent, _ := uc.Calculate(ctx, CalcInput{FromRegion: "Ташкент", ToRegion: "Самарканд", VehicleType: entity.VehicleTypeClosed, WeightKg: 20_000})
	if tent.OverCapacity {
		t.Fatalf("20 т в тент помещается: %+v", tent)
	}
	// Заявка через границу получает ту же надбавку, что и калькулятор.
	q, err := uc.Quote(ctx, []string{"Ташкент", "Шымкент"}, entity.VehicleTypeClosed, 20_000)
	if err != nil || q != shym.TotalUZS {
		t.Fatalf("цена заявки %.0f должна совпадать с калькулятором %.0f (%v)", q, shym.TotalUZS, err)
	}
}

// Расчёт перед созданием заявки с заездами совпадает с ценой самой заявки.
func TestCalculateAllPoints(t *testing.T) {
	uc := &tariffUseCase{tariffRepo: repoAdapter{&fakeRepo{}}}
	ctx := context.Background()
	pts := []string{"Ташкент", "Фергана", "Самарканд"}
	r, err := uc.Calculate(ctx, CalcInput{FromRegion: "Ташкент", ToRegion: "Самарканд", Regions: pts, VehicleType: entity.VehicleTypeIsuzu5, WeightKg: 4000})
	if err != nil {
		t.Fatal(err)
	}
	q, err := uc.Quote(ctx, pts, entity.VehicleTypeIsuzu5, 4000)
	if err != nil || q != r.TotalUZS {
		t.Fatalf("расчёт %.0f, цена заявки %.0f (%v)", r.TotalUZS, q, err)
	}
	direct, _ := uc.Calculate(ctx, CalcInput{FromRegion: "Ташкент", ToRegion: "Самарканд", VehicleType: entity.VehicleTypeIsuzu5, WeightKg: 4000})
	if direct.TotalUZS >= r.TotalUZS {
		t.Fatalf("с заездом в Фергану дороже: %.0f против %.0f", r.TotalUZS, direct.TotalUZS)
	}
}

// repoAdapter дополняет фейк до полного интерфейса хранилища
type repoAdapter struct{ *fakeRepo }

func (repoAdapter) Create(context.Context, *entity.Tariff) error { return nil }
func (repoAdapter) GetByID(context.Context, uuid.UUID) (*entity.Tariff, error) {
	return nil, errors.New("no")
}
func (repoAdapter) Update(context.Context, *entity.Tariff) error     { return nil }
func (r repoAdapter) List(context.Context) ([]*entity.Tariff, error) { return r.list, nil }
