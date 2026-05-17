package entity

import (
	"time"

	"github.com/google/uuid"
)

type Tariff struct {
	ID            uuid.UUID
	FromRegion    string
	ToRegion      string
	VehicleType   VehicleType
	BasePriceUZS  float64 // базовая цена в сумах
	PricePerKmUZS float64
	IsActive      bool
	CreatedAt     time.Time
	UpdatedAt     time.Time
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
