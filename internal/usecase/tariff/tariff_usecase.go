package tariff

import (
	"context"
	"fmt"
	"math"

	"github.com/google/uuid"
	"github.com/truck-delivery/platform/internal/domain/entity"
	"github.com/truck-delivery/platform/internal/domain/repository"
)

type UseCase interface {
	List(ctx context.Context) ([]*entity.Tariff, error)
	Create(ctx context.Context, in CreateInput) (*entity.Tariff, error)
	Update(ctx context.Context, id uuid.UUID, in UpdateInput) (*entity.Tariff, error)
	Calculate(ctx context.Context, in CalcInput) (*CalcResult, error)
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
	DistanceKm  float64 // если 0 — используем базовую цену
}

type CalcResult struct {
	BasePriceUZS  float64 `json:"base_price_uzs"`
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
	t.BasePriceUZS  = in.BasePriceUZS
	t.PricePerKmUZS = in.PricePerKmUZS
	t.IsActive      = in.IsActive
	return t, uc.tariffRepo.Update(ctx, t)
}

func (uc *tariffUseCase) Calculate(ctx context.Context, in CalcInput) (*CalcResult, error) {
	// Ищем тариф по маршруту и типу ТС
	tariff, err := uc.tariffRepo.GetByRoute(ctx, in.FromRegion, in.ToRegion, in.VehicleType)
	
	var base, perKm float64
	if err != nil || tariff == nil {
		// Дефолтные тарифы если нет в БД
		base  = 150_000
		perKm = 1_500
	} else {
		base  = tariff.BasePriceUZS
		perKm = tariff.PricePerKmUZS
	}

	distPrice  := perKm * in.DistanceKm
	// Надбавка за вес: +5% за каждые 5 тонн
	weightTons := in.WeightKg / 1000
	weightSurcharge := base * 0.05 * math.Floor(weightTons/5)

	total := base + distPrice + weightSurcharge

	return &CalcResult{
		BasePriceUZS:     base,
		DistancePriceUZS: distPrice,
		WeightSurcharge:  weightSurcharge,
		TotalUZS:         total,
		Currency:         "UZS",
		Breakdown:        formatBreakdown(base, distPrice, weightSurcharge, total),
	}, nil
}

func formatBreakdown(base, dist, weight, total float64) string {
	return fmt.Sprintf(
		"Базовая: %.0f + Расстояние: %.0f + Надбавка за вес: %.0f = Итого: %.0f сум",
		base, dist, weight, total,
	)
}
