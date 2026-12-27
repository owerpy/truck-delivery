package entity

import (
	"crypto/rand"
	"errors"
	"time"

	"github.com/google/uuid"
)

type OrderStatus string

const (
	OrderStatusCreated       OrderStatus = "created"
	OrderStatusSearching     OrderStatus = "searching"
	OrderStatusDriverPicked  OrderStatus = "driver_picked"
	OrderStatusToPickup      OrderStatus = "to_pickup"      // выехал за грузом
	OrderStatusArrivedPickup OrderStatus = "arrived_pickup" // на погрузке (приехал + ждёт)
	OrderStatusLoading       OrderStatus = "loading"        // не используется (оставлен для БД)
	OrderStatusInProgress    OrderStatus = "in_progress"    // едет доставлять
	OrderStatusCompleted     OrderStatus = "completed"
	OrderStatusCancelled     OrderStatus = "cancelled"
)

// Бронь: водитель взял заявку, заказчик ещё не подтвердил.
const (
	ConfirmPending   = "pending"
	ConfirmConfirmed = "confirmed"
	// ReserveFor — сколько заказчик думает над водителем.
	ReserveFor = 15 * time.Minute
)

// ErrAwaitingConfirm — этап рейса нельзя отметить, пока заказчик не подтвердил водителя.
var ErrAwaitingConfirm = errors.New("ждём подтверждения заказчика")

type DeliveryType string

const (
	DeliveryTypeLocal         DeliveryType = "local"
	DeliveryTypeInternational DeliveryType = "international"
)

// validTransitions описывает разрешённые переходы статусов
var validTransitions = map[OrderStatus][]OrderStatus{
	OrderStatusCreated:       {OrderStatusSearching, OrderStatusCancelled},
	OrderStatusSearching:     {OrderStatusDriverPicked, OrderStatusCancelled},
	OrderStatusDriverPicked:  {OrderStatusToPickup, OrderStatusInProgress, OrderStatusSearching, OrderStatusCancelled},
	OrderStatusToPickup:      {OrderStatusArrivedPickup, OrderStatusInProgress, OrderStatusCancelled},
	OrderStatusArrivedPickup: {OrderStatusInProgress, OrderStatusCancelled},
	OrderStatusLoading:       {OrderStatusInProgress, OrderStatusCancelled},
	OrderStatusInProgress:    {OrderStatusCompleted},
	OrderStatusCompleted:     {},
	OrderStatusCancelled:     {},
}

type Order struct {
	ID                  uuid.UUID
	OrderNumber         string
	CustomerID          uuid.UUID
	AssignedDriverID    *uuid.UUID
	FromCountry         string
	FromRegion          string
	ToCountry           string
	ToRegion            string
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
	ConfirmState        string     // pending | confirmed
	OfferedPrice        *float64   // цена, которую предложил водитель (nil — согласен с ценой заказчика)
	ReservedUntil       *time.Time // до когда заказчик может ответить
	// AskStill – спросили заказчика, нужна ли ещё заявка, и ждём ответа.
	AskStill  bool
	Waypoints []OrderWaypoint
	CreatedAt time.Time
	UpdatedAt time.Time
}

// OrderWaypoint — одна остановка маршрута заявки (по порядку seq).
type OrderWaypoint struct {
	ID      uuid.UUID
	OrderID uuid.UUID
	Seq     int
	Country string
	Region  string
	Comment string
}

func NewOrder(
	customerID uuid.UUID,
	loadAddr, unloadAddr string,
	cargoDesc string,
	weightKg, volumeM3 float64,
	vehicleTypeReq VehicleType,
	deliveryType DeliveryType,
	scheduledAt *time.Time,
	fromCountry, fromRegion, toCountry, toRegion string,
) *Order {
	now := time.Now()
	return &Order{
		ID:               uuid.New(),
		OrderNumber:      GenerateOrderNumber(),
		CustomerID:       customerID,
		LoadAddress:      loadAddr,
		UnloadAddress:    unloadAddr,
		CargoDescription: cargoDesc,
		WeightKg:         weightKg,
		VolumeM3:         volumeM3,
		VehicleTypeReq:   vehicleTypeReq,
		DeliveryType:     deliveryType,
		ScheduledAt:      scheduledAt,
		FromCountry:      fromCountry,
		FromRegion:       fromRegion,
		ToCountry:        toCountry,
		ToRegion:         toRegion,
		Status:           OrderStatusCreated,
		CreatedAt:        now,
		UpdatedAt:        now,
	}
}

// GenerateOrderNumber — короткий читаемый номер заявки (для звонков),
// 6 символов из алфавита без неоднозначных 0/O/1/I.
func GenerateOrderNumber() string {
	const alphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	out := make([]byte, 6)
	for i := range b {
		out[i] = alphabet[int(b[i])%len(alphabet)]
	}
	return string(out)
}

// Transition выполняет переход статуса с проверкой допустимости
// Pending — водитель забронировал, заказчик ещё не ответил.
func (o *Order) Pending() bool { return o.ConfirmState == ConfirmPending }

func (o *Order) Transition(next OrderStatus) error {
	// Пока бронь не подтверждена — ехать нельзя; отменить и вернуть в поиск можно.
	if o.Pending() && next != OrderStatusSearching && next != OrderStatusCancelled {
		return ErrAwaitingConfirm
	}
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

// ── Догруз: совместимость заявок по направлению ──────────────────────────────

// orderCorridor — набор «точек» заявки (область, иначе страна): откуда, куда,
// плюс все промежуточные точки маршрута.
func orderCorridor(o *Order) map[string]bool {
	m := map[string]bool{}
	add := func(region, country string) {
		if region != "" {
			m[region] = true
		} else if country != "" {
			m[country] = true
		}
	}
	add(o.FromRegion, o.FromCountry)
	add(o.ToRegion, o.ToCountry)
	for _, w := range o.Waypoints {
		add(w.Region, w.Country)
	}
	return m
}

// destLabel — пункт назначения заявки (область, иначе страна).
func destLabel(o *Order) string {
	if o.ToRegion != "" {
		return o.ToRegion
	}
	return o.ToCountry
}

// OrdersSameDirection — можно ли догрузить заявку b к заявке a.
// Правило: совпадает область назначения ИЛИ пункт назначения одной заявки
// лежит на маршруте другой (то есть водитель и так туда едет / мимо едет).
func OrdersSameDirection(a, b *Order) bool {
	corridorA := orderCorridor(a)
	corridorB := orderCorridor(b)
	da := destLabel(a)
	db := destLabel(b)
	if da != "" && corridorB[da] {
		return true
	}
	if db != "" && corridorA[db] {
		return true
	}
	return false
}
