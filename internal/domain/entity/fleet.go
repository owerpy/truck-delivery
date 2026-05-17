package entity

import (
	"time"

	"github.com/google/uuid"
)

type Fleet struct {
	ID          uuid.UUID
	OwnerID     uuid.UUID // user_id владельца автопарка
	Name        string
	Description string
	IsActive    bool
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

func NewFleet(ownerID uuid.UUID, name, description string) *Fleet {
	now := time.Now()
	return &Fleet{
		ID:          uuid.New(),
		OwnerID:     ownerID,
		Name:        name,
		Description: description,
		IsActive:    true,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
}

type FleetMemberRole string

const (
	FleetMemberRoleDriver  FleetMemberRole = "driver"
	FleetMemberRoleVehicle FleetMemberRole = "vehicle"
)

type FleetMember struct {
	ID        uuid.UUID
	FleetID   uuid.UUID
	DriverID  *uuid.UUID
	VehicleID *uuid.UUID
	JoinedAt  time.Time
}
