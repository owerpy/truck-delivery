package entity

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

type OrderStatus string

const (
	OrderStatusCreated      OrderStatus = "created"
	OrderStatusSearching    OrderStatus = "searching"
	OrderStatusDriverPicked OrderStatus = "driver_picked"
	OrderStatusInProgress   OrderStatus = "in_progress"
	OrderStatusCompleted    OrderStatus = "completed"
	OrderStatusCancelled    OrderStatus = "cancelled"
)

type DeliveryType string

const (
	DeliveryTypeLocal         DeliveryType = "local"
	DeliveryTypeInternational DeliveryType = "international"
)

// validTransitions описывает разрешённые переходы статусов
var validTransitions = map[OrderStatus][]OrderStatus{
	OrderStatusCreated:      {OrderStatusSearching, OrderStatusCancelled},
	OrderStatusSearching:    {OrderStatusDriverPicked, OrderStatusCancelled},
	OrderStatusDriverPicked: {OrderStatusInProgress, OrderStatusSearching, OrderStatusCancelled},
	OrderStatusInProgress:   {OrderStatusCompleted},
	OrderStatusCompleted:    {},
	OrderStatusCancelled:    {},
}

type Order struct {
	ID                  uuid.UUID
	CustomerID          uuid.UUID
	AssignedDriverID    *uuid.UUID
	LoadAddress         string
	UnloadAddress       string
	CargoDescription    string
	WeightKg            float64
	VolumeM3            float64
	VehicleTypeReq      VehicleType
	ScheduledAt         *time.Time // nil для международных без даты
	DeliveryType        DeliveryType
	Status              OrderStatus
	TotalCost           *float64
	WaitingStartedAt    *time.Time
	WaitingMinutes      int
	WaitingSurchargeUzs float64
	CreatedAt           time.Time
	UpdatedAt           time.Time
}

func NewOrder(
	customerID uuid.UUID,
	loadAddr, unloadAddr string,
	cargoDesc string,
	weightKg, volumeM3 float64,
	vehicleTypeReq VehicleType,
	deliveryType DeliveryType,
	scheduledAt *time.Time,
) *Order {
	now := time.Now()
	return &Order{
		ID:               uuid.New(),
		CustomerID:       customerID,
		LoadAddress:      loadAddr,
		UnloadAddress:    unloadAddr,
		CargoDescription: cargoDesc,
		WeightKg:         weightKg,
		VolumeM3:         volumeM3,
		VehicleTypeReq:   vehicleTypeReq,
		DeliveryType:     deliveryType,
		ScheduledAt:      scheduledAt,
		Status:           OrderStatusCreated,
		CreatedAt:        now,
		UpdatedAt:        now,
	}
}

// Transition выполняет переход статуса с проверкой допустимости
func (o *Order) Transition(next OrderStatus) error {
	allowed, ok := validTransitions[o.Status]
	if !ok {
		return errors.New("unknown current status")
	}
	for _, s := range allowed {
		if s == next {
			o.Status = next
			o.UpdatedAt = time.Now()
			return nil
		}
	}
	return &InvalidTransitionError{From: o.Status, To: next}
}

func (o *Order) AssignDriver(driverID uuid.UUID) error {
	if err := o.Transition(OrderStatusDriverPicked); err != nil {
		return err
	}
	o.AssignedDriverID = &driverID
	return nil
}

func (o *Order) CanBeCancelledBy(userID uuid.UUID, role Role) bool {
	if role == RoleAdmin || role == RoleDispatcher {
		return o.Status != OrderStatusCompleted
	}
	if o.CustomerID == userID {
		return o.Status != OrderStatusInProgress &&
			o.Status != OrderStatusCompleted
	}
	return false
}

// InvalidTransitionError — доменная ошибка перехода статуса
type InvalidTransitionError struct {
	From OrderStatus
	To   OrderStatus
}

func (e *InvalidTransitionError) Error() string {
	return "invalid status transition from " + string(e.From) + " to " + string(e.To)
}
