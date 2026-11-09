package repository

import (
	"context"

	"github.com/google/uuid"
	"github.com/truck-delivery/platform/internal/domain/entity"
)

type UserRepository interface {
	Create(ctx context.Context, user *entity.User) error
	GetByID(ctx context.Context, id uuid.UUID) (*entity.User, error)
	GetByIDs(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]*entity.User, error)
	GetByPhone(ctx context.Context, phone string) (*entity.User, error)
	GetByPhoneAndRole(ctx context.Context, phone string, role entity.Role) (*entity.User, error)
	Update(ctx context.Context, user *entity.User) error
	List(ctx context.Context, filter UserFilter) ([]*entity.User, int64, error)
	GetByInviteCode(ctx context.Context, code string) (*entity.User, error)

	// DeleteAccount — удаление аккаунта по требованию пользователя: стирает
	// персональные данные и закрывает вход. Обязательно для Google Play.
	DeleteAccount(ctx context.Context, id uuid.UUID) error
	// CreateDeletionRequest — заявка с сайта, когда приложение уже удалено.
	CreateDeletionRequest(ctx context.Context, phone, note string) error
	// ListDeletionRequests — заявки для разбора в админке, новые сверху.
	ListDeletionRequests(ctx context.Context, status string, limit int) ([]*entity.DeletionRequest, error)
	// SetDeletionRequestStatus отмечает заявку обработанной или отклонённой.
	SetDeletionRequestStatus(ctx context.Context, id uuid.UUID, status string) error
	// CountNewDeletionRequests — счётчик для бейджа в меню панели.
	CountNewDeletionRequests(ctx context.Context) (int, error)
}

type UserFilter struct {
	Role   *entity.Role
	Status *entity.UserStatus
	Limit  int
	Offset int
}
