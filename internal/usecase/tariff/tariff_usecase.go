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
}

type CalcResult struct {
	DistanceKm       float64 `json:"distance_km"`
	BasePriceUZS     float64 `json:"base_price_uzs"`
	DistancePriceUZS float64 `json:"distance_price_uzs"`
	WeightSurcharge  float64 `json:"weight_surcharge_uzs"`
	TotalUZS         float64 `json:"total_uzs"`
	Currency         string  `json:"currency"`
	Breakdown        string  `json:"breakdown"`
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

// Значения по умолчанию, если админ ещё не завёл тариф для типа кузова.
const (
	defaultBaseUZS  = 150_000
	defaultPerKmUZS = 1_500
)

// pick ищет тариф: сначала на конкретный маршрут, затем общий для типа кузова.
func (uc *tariffUseCase) pick(ctx context.Context, from, to string, vType entity.VehicleType) (base, perKm float64) {
	if t, err := uc.tariffRepo.GetByRoute(ctx, from, to, vType); err == nil && t != nil {
		return t.BasePriceUZS, t.PricePerKmUZS
	}
	if t, err := uc.tariffRepo.GetByRoute(ctx, "", "", vType); err == nil && t != nil {
		return t.BasePriceUZS, t.PricePerKmUZS
	}
	return defaultBaseUZS, defaultPerKmUZS
}

func (uc *tariffUseCase) price(base, perKm, km, weightKg float64) (dist, weight, total float64) {
	dist = perKm * km
	// Надбавка за вес: +5% от базы за каждые полные 5 тонн
	weight = base * 0.05 * math.Floor(weightKg/1000/5)
	total = math.Round((base+dist+weight)/1000) * 1000
	return dist, weight, total
}

func (uc *tariffUseCase) Calculate(ctx context.Context, in CalcInput) (*CalcResult, error) {
	base, perKm := uc.pick(ctx, in.FromRegion, in.ToRegion, in.VehicleType)

	km := in.DistanceKm
	if km <= 0 {
		// Раньше без расстояния считалась только база: Ташкент→Москва = Ташкент→Самарканд.
		km = math.Round(geo.RoadKm(in.FromRegion, in.ToRegion))
	}
	distPrice, weightSurcharge, total := uc.price(base, perKm, km, in.WeightKg)

	return &CalcResult{
		DistanceKm:       km,
		BasePriceUZS:     base,
		DistancePriceUZS: distPrice,
		WeightSurcharge:  weightSurcharge,
		TotalUZS:         total,
		Currency:         "UZS",
		Breakdown:        formatBreakdown(base, distPrice, weightSurcharge, total),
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
	base, perKm := uc.pick(ctx, regions[0], regions[len(regions)-1], vType)
	_, _, total := uc.price(base, perKm, km, weightKg)
	return total, nil
}

func formatBreakdown(base, dist, weight, total float64) string {
	return fmt.Sprintf(
		"Базовая: %.0f + Расстояние: %.0f + Надбавка за вес: %.0f = Итого: %.0f сум",
		base, dist, weight, total,
	)
}
