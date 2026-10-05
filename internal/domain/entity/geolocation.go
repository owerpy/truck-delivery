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

// StaleDriver — водитель с активным рейсом, от которого давно нет координат.
// Используется воркером пробуждения для отправки wake-push.
type StaleDriver struct {
	OrderID  uuid.UUID
	UserID   uuid.UUID
	FCMToken string
}

// NearbyDriver — водитель рядом с точкой (для рассылки «заявка возле вас»).
type NearbyDriver struct {
	UserID     uuid.UUID
	FullName   string
	Phone      string
	FCMToken   string
	Lat        float64
	Lng        float64
	SeenAt     time.Time
	DistanceKm float64
}
