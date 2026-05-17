package order

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	domainerrors "github.com/truck-delivery/platform/internal/domain/errors"
	"github.com/truck-delivery/platform/internal/domain/entity"
	"github.com/truck-delivery/platform/internal/domain/repository"
)

type UseCase interface {
	Create(ctx context.Context, in CreateInput) (*entity.Order, error)
	GetByID(ctx context.Context, id, requesterID uuid.UUID, role entity.Role) (*entity.Order, error)
	List(ctx context.Context, filter repository.OrderFilter) ([]*entity.Order, int64, error)
	Cancel(ctx context.Context, orderID, requesterID uuid.UUID, role entity.Role) error
	AcceptOrder(ctx context.Context, orderID, driverID uuid.UUID) error
	StartDelivery(ctx context.Context, orderID, driverID uuid.UUID) error
	CompleteDelivery(ctx context.Context, orderID, driverID uuid.UUID) error
}

type CreateInput struct {
	CustomerID     uuid.UUID
	LoadAddress    string
	UnloadAddress  string
	CargoDesc      string
	WeightKg       float64
	VolumeM3       float64
	VehicleTypeReq entity.VehicleType
	DeliveryType   entity.DeliveryType
	ScheduledAt    *interface{} // *time.Time через interface для nullable
}

type orderUseCase struct {
	orderRepo  repository.OrderRepository
	driverRepo repository.DriverRepository
}

func New(orderRepo repository.OrderRepository) UseCase {
	return &orderUseCase{orderRepo: orderRepo}
}

func NewWithDriver(orderRepo repository.OrderRepository, driverRepo repository.DriverRepository) UseCase {
	return &orderUseCase{orderRepo: orderRepo, driverRepo: driverRepo}
}

func (uc *orderUseCase) Create(ctx context.Context, in CreateInput) (*entity.Order, error) {
	order := entity.NewOrder(
		in.CustomerID,
		in.LoadAddress, in.UnloadAddress,
		in.CargoDesc,
		in.WeightKg, in.VolumeM3,
		in.VehicleTypeReq,
		in.DeliveryType,
		nil, // scheduledAt пробрасывается отдельно
	)

	if err := uc.orderRepo.Create(ctx, order); err != nil {
		return nil, fmt.Errorf("order.Create: %w", err)
	}

	if err := uc.orderRepo.LogStatusChange(ctx, order.ID, "", entity.OrderStatusCreated); err != nil { // from is empty = NULL in DB
		return nil, err
	}

	return order, nil
}

func (uc *orderUseCase) GetByID(ctx context.Context, id, requesterID uuid.UUID, role entity.Role) (*entity.Order, error) {
	order, err := uc.orderRepo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}

	// Проверка доступа: заказчик видит только свои заказы
	if role == entity.RoleCustomer && order.CustomerID != requesterID {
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
	if err := order.Transition(entity.OrderStatusCancelled); err != nil {
		return err
	}

	if err := uc.orderRepo.Update(ctx, order); err != nil {
		return err
	}

	return uc.orderRepo.LogStatusChange(ctx, order.ID, prev, entity.OrderStatusCancelled)
}

func (uc *orderUseCase) AcceptOrder(ctx context.Context, orderID, userID uuid.UUID) error {
	order, err := uc.orderRepo.GetByID(ctx, orderID)
	if err != nil {
		return err
	}
	if order.Status != entity.OrderStatusSearching {
		return domainerrors.ErrInvalidTransition
	}

	// Получаем driver_profile.id по user_id (FK в orders идёт на driver_profiles)
	var driverProfileID uuid.UUID
	if uc.driverRepo != nil {
		profile, err := uc.driverRepo.GetByUserID(ctx, userID)
		if err != nil {
			return fmt.Errorf("driver profile not found: %w", err)
		}
		driverProfileID = profile.ID
	} else {
		driverProfileID = userID // fallback
	}

	prev := order.Status
	order.AssignedDriverID = &driverProfileID
	order.Status = entity.OrderStatusDriverPicked
	if err := uc.orderRepo.Update(ctx, order); err != nil {
		return err
	}
	return uc.orderRepo.LogStatusChange(ctx, order.ID, prev, entity.OrderStatusDriverPicked)
}

func (uc *orderUseCase) StartDelivery(ctx context.Context, orderID, driverID uuid.UUID) error {
	order, err := uc.orderRepo.GetByID(ctx, orderID)
	if err != nil {
		return err
	}

	if order.AssignedDriverID == nil || *order.AssignedDriverID != driverID {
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

func (uc *orderUseCase) CompleteDelivery(ctx context.Context, orderID, driverID uuid.UUID) error {
	order, err := uc.orderRepo.GetByID(ctx, orderID)
	if err != nil {
		return err
	}

	if order.AssignedDriverID == nil || *order.AssignedDriverID != driverID {
		return domainerrors.ErrForbidden
	}

	prev := order.Status
	if err := order.Transition(entity.OrderStatusCompleted); err != nil {
		return err
	}

	if err := uc.orderRepo.Update(ctx, order); err != nil {
		return err
	}

	return uc.orderRepo.LogStatusChange(ctx, order.ID, prev, entity.OrderStatusCompleted)
}
