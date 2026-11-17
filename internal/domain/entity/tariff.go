package entity

import (
	"time"

	"github.com/google/uuid"
)

// Пустые FromRegion/ToRegion — тариф на любой маршрут для этого типа кузова.
type Tariff struct {
	ID            uuid.UUID   `json:"id"`
	FromRegion    string      `json:"from_region"`
	ToRegion      string      `json:"to_region"`
	VehicleType   VehicleType `json:"vehicle_type"`
	BasePriceUZS  float64     `json:"base_price_uzs"` // базовая цена в сумах
	PricePerKmUZS float64     `json:"price_per_km_uzs"`
	IsActive      bool        `json:"is_active"`
	CreatedAt     time.Time   `json:"created_at"`
	UpdatedAt     time.Time   `json:"updated_at"`
}

func NewTariff(fromRegion, toRegion string, vType VehicleType, basePrice, pricePerKm float64) *Tariff {
	now := time.Now()
	return &Tariff{
		ID:            uuid.New(),
		FromRegion:    fromRegion,
		ToRegion:      toRegion,
		VehicleType:   vType,
		BasePriceUZS:  basePrice,
		PricePerKmUZS: pricePerKm,
		IsActive:      true,
		CreatedAt:     now,
		UpdatedAt:     now,
	}
}

func (t *Tariff) Calculate(distanceKm float64) float64 {
	return t.BasePriceUZS + t.PricePerKmUZS*distanceKm
}
