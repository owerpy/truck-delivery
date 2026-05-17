package admin

import (
	"context"

	"github.com/google/uuid"
	domainerrors "github.com/truck-delivery/platform/internal/domain/errors"
	"github.com/truck-delivery/platform/internal/domain/entity"
	"github.com/truck-delivery/platform/internal/domain/repository"
)

type UseCase interface {
	ListUsers(ctx context.Context, f repository.UserFilter) ([]*entity.User, int64, error)
	BlockUser(ctx context.Context, userID uuid.UUID) error
	UnblockUser(ctx context.Context, userID uuid.UUID) error
	ListOrders(ctx context.Context, f repository.OrderFilter) ([]*entity.Order, int64, error)
	GetStats(ctx context.Context) (*Stats, error)
}

type Stats struct {
	TotalUsers        int64
	ActiveDrivers     int64
	OrdersToday       int64
	OrdersCompleted   int64
	OrdersCancelled   int64
}

type adminUseCase struct {
	userRepo  repository.UserRepository
	orderRepo repository.OrderRepository
}

func New(userRepo repository.UserRepository, orderRepo repository.OrderRepository) UseCase {
	return &adminUseCase{userRepo: userRepo, orderRepo: orderRepo}
}

func (uc *adminUseCase) ListUsers(ctx context.Context, f repository.UserFilter) ([]*entity.User, int64, error) {
	return uc.userRepo.List(ctx, f)
}

func (uc *adminUseCase) BlockUser(ctx context.Context, userID uuid.UUID) error {
	user, err := uc.userRepo.GetByID(ctx, userID)
	if err != nil {
		return err
	}
	if user.Role == entity.RoleAdmin {
		return domainerrors.ErrForbidden
	}
	user.Block()
	return uc.userRepo.Update(ctx, user)
}

func (uc *adminUseCase) UnblockUser(ctx context.Context, userID uuid.UUID) error {
	user, err := uc.userRepo.GetByID(ctx, userID)
	if err != nil {
		return err
	}
	user.Activate()
	return uc.userRepo.Update(ctx, user)
}

func (uc *adminUseCase) ListOrders(ctx context.Context, f repository.OrderFilter) ([]*entity.Order, int64, error) {
	return uc.orderRepo.List(ctx, f)
}

func (uc *adminUseCase) GetStats(ctx context.Context) (*Stats, error) {
	// Общее количество пользователей
	_, totalUsers, err := uc.userRepo.List(ctx, repository.UserFilter{Limit: 1})
	if err != nil {
		return nil, err
	}

	// Активные водители
	driverRole := entity.RoleDriver
	activeStatus := entity.UserStatusActive
	_, activeDrivers, err := uc.userRepo.List(ctx, repository.UserFilter{
		Role:   &driverRole,
		Status: &activeStatus,
		Limit:  1,
	})
	if err != nil {
		return nil, err
	}

	// Завершённые заказы
	completedStatus := entity.OrderStatusCompleted
	_, completedOrders, err := uc.orderRepo.List(ctx, repository.OrderFilter{
		Status: &completedStatus,
		Limit:  1,
	})
	if err != nil {
		return nil, err
	}

	// Отменённые заказы
	cancelledStatus := entity.OrderStatusCancelled
	_, cancelledOrders, err := uc.orderRepo.List(ctx, repository.OrderFilter{
		Status: &cancelledStatus,
		Limit:  1,
	})
	if err != nil {
		return nil, err
	}

	return &Stats{
		TotalUsers:      totalUsers,
		ActiveDrivers:   activeDrivers,
		OrdersCompleted: completedOrders,
		OrdersCancelled: cancelledOrders,
	}, nil
}
