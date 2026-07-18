package entity

import (
	"time"

	"github.com/google/uuid"
)

type AssignmentStatus string

const (
	AssignmentStatusPending  AssignmentStatus = "pending" // оферта отправлена водителю +
	AssignmentStatusAccepted AssignmentStatus = "accepted"
	AssignmentStatusRejected AssignmentStatus = "rejected"
	AssignmentStatusExpired  AssignmentStatus = "expired" // таймаут истёк
)

// OfferTimeoutSeconds — сколько секунд водитель может принять заявку
const OfferTimeoutSeconds = 60

type Assignment struct {
	ID          uuid.UUID
	OrderID     uuid.UUID
	DriverID    uuid.UUID
	VehicleID   uuid.UUID
	Status      AssignmentStatus
	OfferedAt   time.Time
	RespondedAt *time.Time
	CreatedAt   time.Time
}

func NewAssignment(orderID, driverID, vehicleID uuid.UUID) *Assignment {
	now := time.Now()
	return &Assignment{
		ID:        uuid.New(),
		OrderID:   orderID,
		DriverID:  driverID,
		VehicleID: vehicleID,
		Status:    AssignmentStatusPending,
		OfferedAt: now,
		CreatedAt: now,
	}
}

func (a *Assignment) Accept() {
	now := time.Now()
	a.Status = AssignmentStatusAccepted
	a.RespondedAt = &now
}

func (a *Assignment) Reject() {
	now := time.Now()
	a.Status = AssignmentStatusRejected
	a.RespondedAt = &now
}

func (a *Assignment) IsExpired() bool {
	return a.Status == AssignmentStatusPending &&
		time.Since(a.OfferedAt).Seconds() > OfferTimeoutSeconds
}

func (a *Assignment) Expire() {
	a.Status = AssignmentStatusExpired
}
