package order

import (
	"context"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/google/uuid"
	"github.com/truck-delivery/platform/internal/domain/entity"
	domainerrors "github.com/truck-delivery/platform/internal/domain/errors"
	"github.com/truck-delivery/platform/internal/domain/repository"
)

type UseCase interface {
	Create(ctx context.Context, in CreateInput) (*entity.Order, error)
	GetByID(ctx context.Context, id, requesterID uuid.UUID, role entity.Role) (*entity.Order, error)
	List(ctx context.Context, filter repository.OrderFilter) ([]*entity.Order, int64, error)
	Cancel(ctx context.Context, orderID, requesterID uuid.UUID, role entity.Role) error
	AcceptOrder(ctx context.Context, orderID, driverID uuid.UUID) error
	DepartToPickup(ctx context.Context, orderID, driverID uuid.UUID) error
	ArriveAtPickup(ctx context.Context, orderID, driverID uuid.UUID) error
	StartLoading(ctx context.Context, orderID, driverID uuid.UUID) error
	StartDelivery(ctx context.Context, orderID, driverID uuid.UUID) error
	CompleteDelivery(ctx context.Context, orderID, driverID uuid.UUID) error
	CompleteByStaff(ctx context.Context, orderID uuid.UUID) error
	StartWaiting(ctx context.Context, orderID, driverUserID uuid.UUID) error
	StopWaiting(ctx context.Context, orderID, driverUserID uuid.UUID) (*WaitingResult, error)

	// Бронь с подтверждением (reservation.go).
	ReserveOrder(ctx context.Context, orderID, driverUserID uuid.UUID, offer *float64) (*entity.Order, error)
	ConfirmDriver(ctx context.Context, orderID, customerUserID uuid.UUID, role entity.Role) (*entity.Order, *entity.DriverProfile, error)
	DeclineDriver(ctx context.Context, orderID, customerUserID uuid.UUID, role entity.Role) (*entity.Order, *entity.DriverProfile, error)
	ReleaseByDriver(ctx context.Context, orderID, driverUserID uuid.UUID) (*entity.Order, error)
	ExpireReservations(ctx context.Context) ([]ReservationEvent, error)
}

type CreateInput struct {
	CustomerID     uuid.UUID
	LoadAddress    string
	UnloadAddress  string
	FromCountry    string
	FromRegion     string
	ToCountry      string
	ToRegion       string
	CargoDesc      string
	WeightKg       float64
	VolumeM3       float64
	VehicleTypeReq entity.VehicleType
	DeliveryType   entity.DeliveryType
	ScheduledAt    *time.Time
	Waypoints      []entity.OrderWaypoint
	// PriceUZS — цена, которую назвал заказчик; 0 — считаем по тарифу.
	PriceUZS float64
	// Negotiable — "договорная": заявка без цены, PriceUZS и тариф не нужны.
	Negotiable bool
}

// Пределы цены заказчика: ниже — опечатка в нулях, выше — не бывает.
const (
	MinPriceUZS = 10_000
	MaxPriceUZS = 1_000_000_000
)

// ErrBadPrice — цена заказчика вне разумных пределов.
var ErrBadPrice = errors.New("укажите цену от 10 000 до 1 000 000 000 сум")

// Pricer считает стоимость заявки по тарифу (реализует tariff.UseCase).
type Pricer interface {
	Quote(ctx context.Context, regions []string, vType entity.VehicleType, weightKg float64) (float64, error)
}

type orderUseCase struct {
	orderRepo   repository.OrderRepository
	driverRepo  repository.DriverRepository
	vehicleRepo repository.VehicleRepository
	pricer      Pricer
	clock       func() time.Time // для тестов
}

func New(orderRepo repository.OrderRepository) UseCase {
	return &orderUseCase{orderRepo: orderRepo}
}

func NewWithDriver(orderRepo repository.OrderRepository, driverRepo repository.DriverRepository) UseCase {
	return &orderUseCase{orderRepo: orderRepo, driverRepo: driverRepo}
}

// NewWithPricer — как NewWithDriver, плюс цена заявки по тарифу при создании.
func NewWithPricer(orderRepo repository.OrderRepository, driverRepo repository.DriverRepository, pricer Pricer) UseCase {
	return &orderUseCase{orderRepo: orderRepo, driverRepo: driverRepo, pricer: pricer}
}

// driverProfile резолвит driver_profile по user_id. Если driverRepo не задан —
// возвращает синтетический профиль с ID = userID (fallback для упрощённых сборок).
func (uc *orderUseCase) driverProfile(ctx context.Context, userID uuid.UUID) (*entity.DriverProfile, error) {
	if uc.driverRepo == nil {
		return &entity.DriverProfile{ID: userID, UserID: userID}, nil
	}
	p, err := uc.driverRepo.GetByUserID(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("driver profile not found: %w", err)
	}
	return p, nil
}

func (uc *orderUseCase) Create(ctx context.Context, in CreateInput) (*entity.Order, error) {
	if in.Negotiable {
		in.PriceUZS = 0
	}
	if in.PriceUZS != 0 && (in.PriceUZS < MinPriceUZS || in.PriceUZS > MaxPriceUZS) {
		return nil, ErrBadPrice
	}
	order := entity.NewOrder(
		in.CustomerID,
		in.LoadAddress, in.UnloadAddress,
		in.CargoDesc,
		in.WeightKg, in.VolumeM3,
		in.VehicleTypeReq,
		in.DeliveryType,
		in.ScheduledAt,
		in.FromCountry, in.FromRegion, in.ToCountry, in.ToRegion,
	)

	// Мультиточечный маршрут: from/to = первая/последняя точка (совместимость).
	if len(in.Waypoints) >= 2 {
		order.Waypoints = in.Waypoints
		first := in.Waypoints[0]
		last := in.Waypoints[len(in.Waypoints)-1]
		order.FromCountry, order.FromRegion = first.Country, first.Region
		order.ToCountry, order.ToRegion = last.Country, last.Region
	}

	// Цена заказчика главнее тарифа. Иначе — по тарифу: без цены водители берут заявку хуже.
	if in.PriceUZS > 0 {
		p := math.Round(in.PriceUZS)
		order.TotalCost = &p
	} else if uc.pricer != nil && !in.Negotiable {
		regions := []string{order.FromRegion, order.ToRegion}
		if len(order.Waypoints) >= 2 {
			regions = regions[:0]
			for _, w := range order.Waypoints {
				regions = append(regions, w.Region)
			}
		}
		if cost, err := uc.pricer.Quote(ctx, regions, order.VehicleTypeReq, order.WeightKg); err == nil && cost > 0 {
			order.TotalCost = &cost
		}
	}

	if err := uc.orderRepo.Create(ctx, order); err != nil {
		return nil, fmt.Errorf("order.Create: %w", err)
	}
	if err := uc.orderRepo.LogStatusChange(ctx, order.ID, "", entity.OrderStatusCreated); err != nil {
		return nil, err
	}

	// Сразу переводим заявку в поиск водителя (синхронно, без отдельного воркера).
	prev := order.Status
	if err := order.Transition(entity.OrderStatusSearching); err != nil {
		return nil, err
	}
	if err := uc.orderRepo.Update(ctx, order); err != nil {
		return nil, err
	}
	if err := uc.orderRepo.LogStatusChange(ctx, order.ID, prev, entity.OrderStatusSearching); err != nil {
		return nil, err
	}

	return order, nil
}

func (uc *orderUseCase) GetByID(ctx context.Context, id, requesterID uuid.UUID, role entity.Role) (*entity.Order, error) {
	order, err := uc.orderRepo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}

	switch role {
	case entity.RoleAdmin, entity.RoleDispatcher:
		// доступ ко всем заявкам
	case entity.RoleCustomer:
		if order.CustomerID != requesterID {
			return nil, domainerrors.ErrForbidden
		}
	case entity.RoleDriver:
		profile, perr := uc.driverProfile(ctx, requesterID)
		if perr != nil {
			return nil, domainerrors.ErrForbidden
		}
		// Водитель видит свои назначенные заявки ИЛИ доступные к принятию (в поиске).
		// Принятые другими водителями заявки остаются скрытыми (403).
		assigned := order.AssignedDriverID != nil && *order.AssignedDriverID == profile.ID
		if !assigned && order.Status != entity.OrderStatusSearching {
			return nil, domainerrors.ErrForbidden
		}
	default:
		// fleet_owner и прочие роли используют профильные эндпоинты, а не /orders/:id
		return nil, domainerrors.ErrForbidden
	}

	return order, nil
}

func (uc *orderUseCase) List(ctx context.Context, filter repository.OrderFilter) ([]*entity.Order, int64, error) {
	return uc.orderRepo.List(ctx, filter)
}

func (uc *orderUseCase) Cancel(ctx context.Context, orderID, requesterID uuid.UUID, role entity.Role) error {
	order, err := uc.orderRepo.GetByID(ctx, orderID)
	if err != nil {
		return err
	}

	if !order.CanBeCancelledBy(requesterID, role) {
		return domainerrors.ErrForbidden
	}

	prev := order.Status
	assignedDriver := order.AssignedDriverID
	if err := order.Transition(entity.OrderStatusCancelled); err != nil {
		return err
	}
	if err := uc.orderRepo.Update(ctx, order); err != nil {
		return err
	}
	// Освобождаем водителя, если он был назначен.
	if assignedDriver != nil && uc.driverRepo != nil {
		if p, gerr := uc.driverRepo.GetByID(ctx, *assignedDriver); gerr == nil {
			p.GoOnline()
			_ = uc.driverRepo.Update(ctx, p)
		}
	}
	return uc.orderRepo.LogStatusChange(ctx, order.ID, prev, entity.OrderStatusCancelled)
}

func (uc *orderUseCase) transitionByDriver(ctx context.Context, orderID, userID uuid.UUID, to entity.OrderStatus) error {
	order, err := uc.orderRepo.GetByID(ctx, orderID)
	if err != nil {
		return err
	}
	profile, err := uc.driverProfile(ctx, userID)
	if err != nil {
		return domainerrors.ErrForbidden
	}
	if order.AssignedDriverID == nil || *order.AssignedDriverID != profile.ID {
		return domainerrors.ErrForbidden
	}
	prev := order.Status
	if err := order.Transition(to); err != nil {
		return err
	}
	if err := uc.orderRepo.Update(ctx, order); err != nil {
		return err
	}
	return uc.orderRepo.LogStatusChange(ctx, order.ID, prev, to)
}

// DepartToPickup — водитель выехал за грузом (к месту погрузки).
func (uc *orderUseCase) DepartToPickup(ctx context.Context, orderID, userID uuid.UUID) error {
	return uc.transitionByDriver(ctx, orderID, userID, entity.OrderStatusToPickup)
}

// ArriveAtPickup — водитель приехал к месту погрузки.
func (uc *orderUseCase) ArriveAtPickup(ctx context.Context, orderID, userID uuid.UUID) error {
	return uc.transitionByDriver(ctx, orderID, userID, entity.OrderStatusArrivedPickup)
}

// StartLoading — водитель ожидает/начал погрузку.
func (uc *orderUseCase) StartLoading(ctx context.Context, orderID, userID uuid.UUID) error {
	return uc.transitionByDriver(ctx, orderID, userID, entity.OrderStatusLoading)
}

func (uc *orderUseCase) StartDelivery(ctx context.Context, orderID, userID uuid.UUID) error {
	order, err := uc.orderRepo.GetByID(ctx, orderID)
	if err != nil {
		return err
	}
	profile, err := uc.driverProfile(ctx, userID)
	if err != nil {
		return domainerrors.ErrForbidden
	}
	if order.AssignedDriverID == nil || *order.AssignedDriverID != profile.ID {
		return domainerrors.ErrForbidden
	}

	prev := order.Status
	if err := order.Transition(entity.OrderStatusInProgress); err != nil {
		return err
	}
	if err := uc.orderRepo.Update(ctx, order); err != nil {
		return err
	}
	return uc.orderRepo.LogStatusChange(ctx, order.ID, prev, entity.OrderStatusInProgress)
}

func (uc *orderUseCase) CompleteDelivery(ctx context.Context, orderID, userID uuid.UUID) error {
	order, err := uc.orderRepo.GetByID(ctx, orderID)
	if err != nil {
		return err
	}
	profile, err := uc.driverProfile(ctx, userID)
	if err != nil {
		return domainerrors.ErrForbidden
	}
	if order.AssignedDriverID == nil || *order.AssignedDriverID != profile.ID {
		return domainerrors.ErrForbidden
	}

	return uc.complete(ctx, order, profile)
}

// CompleteByStaff — рейс завершает сотрудник панели: водитель довёз груз, но не отметил.
func (uc *orderUseCase) CompleteByStaff(ctx context.Context, orderID uuid.UUID) error {
	order, err := uc.orderRepo.GetByID(ctx, orderID)
	if err != nil {
		return err
	}
	var profile *entity.DriverProfile
	if order.AssignedDriverID != nil && uc.driverRepo != nil {
		profile, _ = uc.driverRepo.GetByID(ctx, *order.AssignedDriverID)
	}
	return uc.complete(ctx, order, profile)
}

func (uc *orderUseCase) complete(ctx context.Context, order *entity.Order, profile *entity.DriverProfile) error {
	prev := order.Status
	if err := order.Transition(entity.OrderStatusCompleted); err != nil {
		return err
	}
	if err := uc.orderRepo.Update(ctx, order); err != nil {
		return err
	}
	// Освобождаем водителя.
	if uc.driverRepo != nil && profile != nil {
		profile.GoOnline()
		_ = uc.driverRepo.Update(ctx, profile)
	}
	return uc.orderRepo.LogStatusChange(ctx, order.ID, prev, entity.OrderStatusCompleted)
}
