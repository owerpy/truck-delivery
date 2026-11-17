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

// repoAdapter дополняет фейк до полного интерфейса хранилища
type repoAdapter struct{ *fakeRepo }

func (repoAdapter) Create(context.Context, *entity.Tariff) error { return nil }
func (repoAdapter) GetByID(context.Context, uuid.UUID) (*entity.Tariff, error) {
	return nil, errors.New("no")
}
func (repoAdapter) Update(context.Context, *entity.Tariff) error     { return nil }
func (r repoAdapter) List(context.Context) ([]*entity.Tariff, error) { return r.list, nil }
