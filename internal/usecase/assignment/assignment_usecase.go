package assignment

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	domainerrors "github.com/truck-delivery/platform/internal/domain/errors"
	"github.com/truck-delivery/platform/internal/domain/entity"
	"github.com/truck-delivery/platform/internal/domain/repository"
)

type UseCase interface {
	// StartSearch запускает поиск водителя для заявки
	StartSearch(ctx context.Context, orderID uuid.UUID) error
	// AcceptOffer — водитель принимает заявку
	AcceptOffer(ctx context.Context, assignmentID, driverID uuid.UUID) error
	// RejectOffer — водитель отказывается, система ищет следующего
	RejectOffer(ctx context.Context, assignmentID, driverID uuid.UUID) error
	// ExpireAndReassign — вызывается воркером для просроченных pending
	ExpireAndReassign(ctx context.Context) error
}

type assignmentUseCase struct {
	orderRepo      repository.OrderRepository
	assignmentRepo repository.AssignmentRepository
	driverRepo     repository.DriverRepository
}

func New(
	orderRepo repository.OrderRepository,
	assignmentRepo repository.AssignmentRepository,
	driverRepo repository.DriverRepository,
) UseCase {
	return &assignmentUseCase{
		orderRepo:      orderRepo,
		assignmentRepo: assignmentRepo,
		driverRepo:     driverRepo,
	}
}

func (uc *assignmentUseCase) StartSearch(ctx context.Context, orderID uuid.UUID) error {
	order, err := uc.orderRepo.GetByID(ctx, orderID)
	if err != nil {
		return err
	}

	prev := order.Status
	if err := order.Transition(entity.OrderStatusSearching); err != nil {
		return err
	}
	if err := uc.orderRepo.Update(ctx, order); err != nil {
		return err
	}
	if err := uc.orderRepo.LogStatusChange(ctx, order.ID, prev, entity.OrderStatusSearching); err != nil {
		return err
	}

	return uc.offerToNextDriver(ctx, order)
}

func (uc *assignmentUseCase) AcceptOffer(ctx context.Context, assignmentID, driverID uuid.UUID) error {
	a, err := uc.assignmentRepo.GetByID(ctx, assignmentID)
	if err != nil {
		return err
	}

	if a.DriverID != driverID {
		return domainerrors.ErrForbidden
	}
	if a.IsExpired() {
		return domainerrors.ErrDriverNotAvail
	}

	a.Accept()
	if err := uc.assignmentRepo.Update(ctx, a); err != nil {
		return err
	}

	// Обновляем заявку
	order, err := uc.orderRepo.GetByID(ctx, a.OrderID)
	if err != nil {
		return err
	}

	prev := order.Status
	if err := order.AssignDriver(driverID); err != nil {
		return err
	}
	if err := uc.orderRepo.Update(ctx, order); err != nil {
		return err
	}
	if err := uc.orderRepo.LogStatusChange(ctx, order.ID, prev, entity.OrderStatusDriverPicked); err != nil {
		return err
	}

	// Ставим водителя busy
	profile, err := uc.driverRepo.GetByUserID(ctx, driverID)
	if err != nil {
		return err
	}
	profile.SetBusy()
	return uc.driverRepo.Update(ctx, profile)
}

func (uc *assignmentUseCase) RejectOffer(ctx context.Context, assignmentID, driverID uuid.UUID) error {
	a, err := uc.assignmentRepo.GetByID(ctx, assignmentID)
	if err != nil {
		return err
	}

	if a.DriverID != driverID {
		return domainerrors.ErrForbidden
	}

	a.Reject()
	if err := uc.assignmentRepo.Update(ctx, a); err != nil {
		return err
	}

	order, err := uc.orderRepo.GetByID(ctx, a.OrderID)
	if err != nil {
		return err
	}

	return uc.offerToNextDriver(ctx, order)
}

func (uc *assignmentUseCase) ExpireAndReassign(ctx context.Context) error {
	expired, err := uc.assignmentRepo.GetExpiredPending(ctx)
	if err != nil {
		return err
	}

	for _, a := range expired {
		a.Expire()
		if err := uc.assignmentRepo.Update(ctx, a); err != nil {
			continue
		}

		order, err := uc.orderRepo.GetByID(ctx, a.OrderID)
		if err != nil {
			continue
		}

		if err := uc.offerToNextDriver(ctx, order); err != nil {
			// Если нет водителей — оставляем в searching
			_ = err
		}
	}
	return nil
}

// offerToNextDriver находит подходящего водителя и создаёт новый Assignment
func (uc *assignmentUseCase) offerToNextDriver(ctx context.Context, order *entity.Order) error {
	// Собираем уже отказавшихся/просроченных водителей для исключения
	// (упрощённая версия — просто ищем первого доступного)
	candidates, err := uc.driverRepo.FindAvailable(ctx, repository.DriverAvailableFilter{
		VehicleType: order.VehicleTypeReq,
		WeightKg:    order.WeightKg,
		VolumeM3:    order.VolumeM3,
		Limit:       1,
	})
	if err != nil {
		return err
	}

	if len(candidates) == 0 {
		return domainerrors.ErrNoDriversFound
	}

	candidate := candidates[0]
	a := entity.NewAssignment(order.ID, candidate.Driver.UserID, candidate.Vehicle.ID)

	if err := uc.assignmentRepo.Create(ctx, a); err != nil {
		return fmt.Errorf("offerToNextDriver create assignment: %w", err)
	}

	return nil
}
