package tariff

import (
	"context"
	"fmt"
	"math"

	"github.com/google/uuid"
	"github.com/truck-delivery/platform/internal/domain/entity"
	"github.com/truck-delivery/platform/internal/domain/repository"
	"github.com/truck-delivery/platform/pkg/geo"
)

type UseCase interface {
	List(ctx context.Context) ([]*entity.Tariff, error)
	Create(ctx context.Context, in CreateInput) (*entity.Tariff, error)
	Update(ctx context.Context, id uuid.UUID, in UpdateInput) (*entity.Tariff, error)
	Calculate(ctx context.Context, in CalcInput) (*CalcResult, error)
	// Quote — стоимость заявки по маршруту через все точки (для цены при создании).
	Quote(ctx context.Context, regions []string, vType entity.VehicleType, weightKg float64) (float64, error)
}

type CreateInput struct {
	FromRegion    string
	ToRegion      string
	VehicleType   entity.VehicleType
	BasePriceUZS  float64
	PricePerKmUZS float64
}

type UpdateInput struct {
	BasePriceUZS  float64
	PricePerKmUZS float64
	IsActive      bool
}

type CalcInput struct {
	FromRegion  string
	ToRegion    string
	VehicleType entity.VehicleType
	WeightKg    float64
	VolumeM3    float64
	DistanceKm  float64 // если 0 — считаем по центрам областей (pkg/geo)
	// Regions — все точки маршрута по порядку; если их две и больше, From/To берутся из них.
	Regions []string
}

type CalcResult struct {
	DistanceKm       float64 `json:"distance_km"`
	BasePriceUZS     float64 `json:"base_price_uzs"`
	DistancePriceUZS float64 `json:"distance_price_uzs"`
	WeightSurcharge  float64 `json:"weight_surcharge_uzs"`
	TotalUZS         float64 `json:"total_uzs"`
	Currency         string  `json:"currency"`
	Breakdown        string  `json:"breakdown"`
	// BorderUZS — часть базовой цены за пересечение границы (уже входит в BasePriceUZS).
	BorderUZS     float64 `json:"border_uzs"`
	International bool    `json:"international"`
	// CapacityKg — сколько берёт выбранный кузов; OverCapacity — груз тяжелее.
	CapacityKg   float64 `json:"capacity_kg"`
	OverCapacity bool    `json:"over_capacity"`
}

type tariffUseCase struct {
	tariffRepo repository.TariffRepository
}

func New(tariffRepo repository.TariffRepository) UseCase {
	return &tariffUseCase{tariffRepo: tariffRepo}
}

func (uc *tariffUseCase) List(ctx context.Context) ([]*entity.Tariff, error) {
	return uc.tariffRepo.List(ctx)
}

func (uc *tariffUseCase) Create(ctx context.Context, in CreateInput) (*entity.Tariff, error) {
	t := &entity.Tariff{
		ID:            uuid.New(),
		FromRegion:    in.FromRegion,
		ToRegion:      in.ToRegion,
		VehicleType:   in.VehicleType,
		BasePriceUZS:  in.BasePriceUZS,
		PricePerKmUZS: in.PricePerKmUZS,
		IsActive:      true,
	}
	return t, uc.tariffRepo.Create(ctx, t)
}

func (uc *tariffUseCase) Update(ctx context.Context, id uuid.UUID, in UpdateInput) (*entity.Tariff, error) {
	t, err := uc.tariffRepo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	t.BasePriceUZS = in.BasePriceUZS
	t.PricePerKmUZS = in.PricePerKmUZS
	t.IsActive = in.IsActive
	return t, uc.tariffRepo.Update(ctx, t)
}

// classRate — ориентир цены для типа кузова: база, цена за км и грузоподъёмность.
type classRate struct{ base, perKm, capacityKg float64 }

// defaultRates — рыночные ориентиры, пока админ не завёл свой тариф на тип кузова.
// Раньше для всех кузовов была одна ставка (150 000 + 1 500 за км): цена не зависела
// от машины и была раз в десять ниже рынка. Ставки сверены с ценами в объявлениях
// о грузах (декабрь 2026): 20–25 т Ташкент→Джизак 4,5 млн, Ташкент→Навои 10 млн,
// Ташкент→Хорезм 16,6 млн; Исузу Фергана→Самарканд 4 млн; Чакман Ташкент→Кашкадарья 7 млн.
var defaultRates = map[entity.VehicleType]classRate{
	entity.VehicleTypeLabo:         {100_000, 2_500, 700},
	entity.VehicleTypeGazelle:      {250_000, 4_000, 1_500},
	entity.VehicleTypeIsuzu5:       {500_000, 6_500, 5_000},
	entity.VehicleTypeIsuzu10:      {900_000, 9_000, 10_000},
	entity.VehicleTypeShacman:      {1_300_000, 12_000, 25_000},
	entity.VehicleTypeOpen:         {1_700_000, 14_000, 25_000},
	entity.VehicleTypeClosed:       {1_700_000, 14_000, 25_000},
	entity.VehicleTypeRefrigerator: {2_100_000, 17_000, 22_000},
	entity.VehicleTypeTank:         {2_100_000, 16_000, 25_000},
	entity.VehicleTypeFlatbed:      {2_100_000, 16_000, 25_000},
}

// CapacityKg — сколько обычно берёт такой кузов; 0 — кузов неизвестен.
func CapacityKg(v entity.VehicleType) float64 { return defaultRates[v].capacityKg }

// fallbackRate — кузов, которого нет в таблице: средняя ставка.
var fallbackRate = classRate{1_000_000, 9_000, 0}

// abroadBaseFactor — на маршруте за границу база удваивается: очередь на границе и простой.
// Сверено с объявлениями Ташкент→Шымкент (около 500 $ за 150 км).
const abroadBaseFactor = 2.0

func rateFor(v entity.VehicleType) classRate {
	if r, ok := defaultRates[v]; ok {
		return r
	}
	return fallbackRate
}

// pick ищет тариф: сначала на конкретный маршрут, затем общий для типа кузова,
// затем ориентир по типу кузова. exact — найден тариф именно на этот маршрут:
// его цена берётся как есть, без надбавки за границу.
func (uc *tariffUseCase) pick(ctx context.Context, from, to string, vType entity.VehicleType) (base, perKm float64, exact bool) {
	if t, err := uc.tariffRepo.GetByRoute(ctx, from, to, vType); err == nil && t != nil {
		return t.BasePriceUZS, t.PricePerKmUZS, true
	}
	if t, err := uc.tariffRepo.GetByRoute(ctx, "", "", vType); err == nil && t != nil {
		return t.BasePriceUZS, t.PricePerKmUZS, false
	}
	r := rateFor(vType)
	return r.base, r.perKm, false
}

// border — надбавка к базе за границу: если хоть одна точка маршрута за рубежом.
func border(base float64, exact bool, regions ...string) float64 {
	if exact {
		return 0
	}
	for _, r := range regions {
		if geo.Abroad(r) {
			return base * (abroadBaseFactor - 1)
		}
	}
	return 0
}

func (uc *tariffUseCase) price(base, borderUZS, perKm, km, weightKg float64) (dist, weight, total float64) {
	dist = perKm * km
	// Надбавка за вес: +5% от базы за каждые полные 5 тонн
	weight = base * 0.05 * math.Floor(weightKg/1000/5)
	total = math.Round((base+borderUZS+dist+weight)/1000) * 1000
	return dist, weight, total
}

func (uc *tariffUseCase) Calculate(ctx context.Context, in CalcInput) (*CalcResult, error) {
	points := []string{in.FromRegion, in.ToRegion}
	if len(in.Regions) >= 2 {
		points = in.Regions
		in.FromRegion, in.ToRegion = points[0], points[len(points)-1]
	}
	base, perKm, exact := uc.pick(ctx, in.FromRegion, in.ToRegion, in.VehicleType)

	km := in.DistanceKm
	if km <= 0 && len(points) > 2 {
		km = math.Round(geo.RouteKm(points)) // заезд в промежуточные точки
	} else if km <= 0 {
		// Раньше без расстояния считалась только база: Ташкент→Москва = Ташкент→Самарканд.
		km = math.Round(geo.RoadKm(in.FromRegion, in.ToRegion))
	}
	borderUZS := border(base, exact, points...)
	distPrice, weightSurcharge, total := uc.price(base, borderUZS, perKm, km, in.WeightKg)
	capKg := rateFor(in.VehicleType).capacityKg

	return &CalcResult{
		DistanceKm:       km,
		BasePriceUZS:     base + borderUZS,
		DistancePriceUZS: distPrice,
		WeightSurcharge:  weightSurcharge,
		TotalUZS:         total,
		Currency:         "UZS",
		Breakdown:        formatBreakdown(base+borderUZS, distPrice, weightSurcharge, total),
		BorderUZS:        borderUZS,
		International:    borderUZS > 0 || geo.Abroad(in.FromRegion) || geo.Abroad(in.ToRegion),
		CapacityKg:       capKg,
		OverCapacity:     capKg > 0 && in.WeightKg > capKg,
	}, nil
}

func (uc *tariffUseCase) Quote(ctx context.Context, regions []string, vType entity.VehicleType, weightKg float64) (float64, error) {
	if len(regions) < 2 {
		return 0, fmt.Errorf("tariff.Quote: нужно минимум две точки")
	}
	km := math.Round(geo.RouteKm(regions))
	if km <= 0 {
		return 0, fmt.Errorf("tariff.Quote: области маршрута не найдены в справочнике")
	}
	base, perKm, exact := uc.pick(ctx, regions[0], regions[len(regions)-1], vType)
	_, _, total := uc.price(base, border(base, exact, regions...), perKm, km, weightKg)
	return total, nil
}

func formatBreakdown(base, dist, weight, total float64) string {
	return fmt.Sprintf(
		"Базовая: %.0f + Расстояние: %.0f + Надбавка за вес: %.0f = Итого: %.0f сум",
		base, dist, weight, total,
	)
}
