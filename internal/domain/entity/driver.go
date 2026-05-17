package entity

import (
	"time"

	"github.com/google/uuid"
)

type DriverStatus string

const (
	DriverStatusOffline   DriverStatus = "offline"
	DriverStatusAvailable DriverStatus = "available"
	DriverStatusBusy      DriverStatus = "busy"
)

type DriverProfile struct {
	ID        uuid.UUID
	UserID    uuid.UUID
	LicenseNo string
	Status    DriverStatus
	FleetID   *uuid.UUID // nil если независимый водитель
	CreatedAt time.Time
	UpdatedAt time.Time
}

func NewDriverProfile(userID uuid.UUID, licenseNo string) *DriverProfile {
	now := time.Now()
	return &DriverProfile{
		ID:        uuid.New(),
		UserID:    userID,
		LicenseNo: licenseNo,
		Status:    DriverStatusOffline,
		CreatedAt: now,
		UpdatedAt: now,
	}
}

func (d *DriverProfile) GoOnline() {
	d.Status = DriverStatusAvailable
	d.UpdatedAt = time.Now()
}

func (d *DriverProfile) GoOffline() {
	d.Status = DriverStatusOffline
	d.UpdatedAt = time.Now()
}

func (d *DriverProfile) SetBusy() {
	d.Status = DriverStatusBusy
	d.UpdatedAt = time.Now()
}

func (d *DriverProfile) IsAvailable() bool {
	return d.Status == DriverStatusAvailable
}
