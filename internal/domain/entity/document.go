package entity

import (
	"time"

	"github.com/google/uuid"
)

type DriverDocument struct {
	ID         uuid.UUID
	DriverID   uuid.UUID
	DocType    string
	DocNumber  string
	ExpiryDate *time.Time
	FileURL    *string
	Status     string
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

func NewDriverDocument(driverID uuid.UUID, docType, docNumber string, expiry *time.Time, fileURL *string) *DriverDocument {
	now := time.Now()
	return &DriverDocument{
		ID:         uuid.New(),
		DriverID:   driverID,
		DocType:    docType,
		DocNumber:  docNumber,
		ExpiryDate: expiry,
		FileURL:    fileURL,
		Status:     "pending",
		CreatedAt:  now,
		UpdatedAt:  now,
	}
}
