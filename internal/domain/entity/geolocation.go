package entity

import (
	"time"

	"github.com/google/uuid"
)

type GeoPoint struct {
	Lat float64 `json:"lat"`
	Lng float64 `json:"lng"`
}

type LocationSnapshot struct {
	ID        uuid.UUID
	DriverID  uuid.UUID
	OrderID   *uuid.UUID // nil если водитель без активного заказа
	Lat       float64
	Lng       float64
	Accuracy  float64
	CreatedAt time.Time
}

func NewLocationSnapshot(driverID uuid.UUID, orderID *uuid.UUID, lat, lng, accuracy float64) *LocationSnapshot {
	return &LocationSnapshot{
		ID:        uuid.New(),
		DriverID:  driverID,
		OrderID:   orderID,
		Lat:       lat,
		Lng:       lng,
		Accuracy:  accuracy,
		CreatedAt: time.Now(),
	}
}

func (l *LocationSnapshot) ToGeoPoint() GeoPoint {
	return GeoPoint{Lat: l.Lat, Lng: l.Lng}
}
