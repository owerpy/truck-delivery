package entity

import (
	"time"

	"github.com/google/uuid"
)

type VehicleType string

const (
	VehicleTypeOpen         VehicleType = "open"
	VehicleTypeClosed       VehicleType = "closed"
	VehicleTypeRefrigerator VehicleType = "refrigerator"
	VehicleTypeTank         VehicleType = "tank"
	VehicleTypeFlatbed      VehicleType = "flatbed"
)

type Vehicle struct {
	ID          uuid.UUID
	DriverID    *uuid.UUID // nil если водитель ещё не привязан (машина добавлена владельцем по номеру)
	FleetID     *uuid.UUID
	PlateNumber string
	Model       string
	Type        VehicleType
	CapacityKg  float64
	VolumeM3    float64
	IsAvailable bool
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

func NewVehicle(driverID uuid.UUID, plateNumber, model string, vType VehicleType, capacityKg, volumeM3 float64) *Vehicle {
	now := time.Now()
	return &Vehicle{
		ID:          uuid.New(),
		DriverID:    &driverID,
		PlateNumber: plateNumber,
		Model:       model,
		Type:        vType,
		CapacityKg:  capacityKg,
		VolumeM3:    volumeM3,
		IsAvailable: true,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
}

// NewFleetVehicle — машина, добавленная владельцем по номеру, ещё без водителя.
func NewFleetVehicle(fleetID uuid.UUID, plateNumber, model string, vType VehicleType, capacityKg, volumeM3 float64) *Vehicle {
	now := time.Now()
	return &Vehicle{
		ID:          uuid.New(),
		DriverID:    nil,
		FleetID:     &fleetID,
		PlateNumber: plateNumber,
		Model:       model,
		Type:        vType,
		CapacityKg:  capacityKg,
		VolumeM3:    volumeM3,
		IsAvailable: true,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
}

func (v *Vehicle) CanCarry(weightKg, volumeM3 float64) bool {
	return v.CapacityKg >= weightKg && v.VolumeM3 >= volumeM3
}
