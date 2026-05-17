package entity

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

type Rating struct {
	ID         uuid.UUID
	OrderID    uuid.UUID
	DriverID   uuid.UUID
	CustomerID uuid.UUID
	Score      int    // 1–5
	Comment    string
	CreatedAt  time.Time
}

func NewRating(orderID, driverID, customerID uuid.UUID, score int, comment string) (*Rating, error) {
	if score < 1 || score > 5 {
		return nil, errors.New("score must be between 1 and 5")
	}
	return &Rating{
		ID:         uuid.New(),
		OrderID:    orderID,
		DriverID:   driverID,
		CustomerID: customerID,
		Score:      score,
		Comment:    comment,
		CreatedAt:  time.Now(),
	}, nil
}

type DriverRatingSummary struct {
	DriverID    uuid.UUID
	Average     float64
	TotalRatings int
}
