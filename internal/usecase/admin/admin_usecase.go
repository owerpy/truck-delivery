package admin

import (
	"context"

	"github.com/google/uuid"
	"github.com/truck-delivery/platform/internal/domain/entity"
	domainerrors "github.com/truck-delivery/platform/internal/domain/errors"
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
	TotalUsers      int64 `json:"total_users"`
	ActiveDrivers   int64 `json:"active_drivers"`
	OrdersToday     int64 `json:"orders_today"`
	OrdersCompleted int64 `json:"orders_completed"`
	OrdersCancelled int64 `json:"orders_cancelled"`

	// Разбивка по ролям — в админке важно видеть не только общее число,
	// но и кого сколько: заказчиков, водителей, автопарков.
	Customers   int64 `json:"customers"`
	Drivers     int64 `json:"drivers"`
	FleetOwners int64 `json:"fleet_owners"`
	Blocked     int64 `json:"blocked"`
	OrdersTotal int64 `json:"orders_total"`
	OrdersOpen  int64 `json:"orders_open"`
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

	ordersToday, err := uc.orderRepo.CountToday(ctx)
	if err != nil {
		return nil, err
	}

	// Счётчики по ролям и статусам: List с Limit=1 возвращает общее число,
	// поэтому строк не тянем, берём только total.
	countUsers := func(role *entity.Role, status *entity.UserStatus) int64 {
		_, n, e := uc.userRepo.List(ctx, repository.UserFilter{
			Role: role, Status: status, Limit: 1,
		})
		if e != nil {
			return 0
		}
		return n
	}
	countOrders := func(status *entity.OrderStatus) int64 {
		_, n, e := uc.orderRepo.List(ctx, repository.OrderFilter{Status: status, Limit: 1})
		if e != nil {
			return 0
		}
		return n
	}

	customerRole := entity.RoleCustomer
	fleetRole := entity.RoleFleetOwner
	blockedStatus := entity.UserStatusBlocked
	createdStatus := entity.OrderStatusCreated
	// Заявка ждёт водителя и пока создана, и пока идёт поиск. Раньше считали
	// только созданные, а заявка сразу уходит в поиск, и плитка показывала ноль.
	searchingStatus := entity.OrderStatusSearching

	return &Stats{
		TotalUsers:      totalUsers,
		ActiveDrivers:   activeDrivers,
		OrdersToday:     ordersToday,
		OrdersCompleted: completedOrders,
		OrdersCancelled: cancelledOrders,

		Customers:   countUsers(&customerRole, nil),
		Drivers:     countUsers(&driverRole, nil),
		FleetOwners: countUsers(&fleetRole, nil),
		Blocked:     countUsers(nil, &blockedStatus),
		OrdersTotal: countOrders(nil),
		OrdersOpen:  countOrders(&createdStatus) + countOrders(&searchingStatus),
	}, nil
}
