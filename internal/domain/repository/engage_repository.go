package repository

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/truck-delivery/platform/internal/domain/entity"
)

// EngageRepository — маршруты-подписки, постоянные водители, цели и сводки.
type EngageRepository interface {
	ListRoutes(ctx context.Context, userID uuid.UUID) ([]*entity.RouteSubscription, error)
	CreateRoute(ctx context.Context, s *entity.RouteSubscription) error
	SetRouteActive(ctx context.Context, userID, id uuid.UUID, active bool) error
	DeleteRoute(ctx context.Context, userID, id uuid.UUID) error
	// MatchRouteUsers — пользователи, чьи активные маршруты подходят под заявку.
	MatchRouteUsers(ctx context.Context, o *entity.Order, exclude uuid.UUID, limit int) ([]uuid.UUID, error)
	// UsersWithRoutes — у кого есть активные маршруты (для утренней сводки).
	UsersWithRoutes(ctx context.Context) ([]uuid.UUID, error)
	// CountOpenForUser — сколько заявок в поиске подходят под маршруты пользователя.
	CountOpenForUser(ctx context.Context, userID uuid.UUID, since time.Time) (int, error)

	// SearchingOrders — заявки в поиске водителя из указанных областей.
	SearchingOrders(ctx context.Context, fromRegions []string, limit int) ([]*entity.Order, error)

	CompletedTrips(ctx context.Context, driverIDs []uuid.UUID, since time.Time) ([]entity.TripEarning, error)
	CustomerOrders(ctx context.Context, customerID uuid.UUID, since time.Time) ([]entity.CustomerOrderRow, error)
	// DriversWorkedWith — водители, с которыми у заказчика были завершённые рейсы (+ число рейсов).
	DriversWorkedWith(ctx context.Context, customerID uuid.UUID) (map[uuid.UUID]int, error)

	ListFavorites(ctx context.Context, customerID uuid.UUID) ([]*entity.FavoriteDriver, error)
	AddFavorite(ctx context.Context, customerID, driverID uuid.UUID) error
	RemoveFavorite(ctx context.Context, customerID, driverID uuid.UUID) error
	FavoriteDriverUserIDs(ctx context.Context, customerID uuid.UUID) ([]uuid.UUID, error)

	GetEngagement(ctx context.Context, userID uuid.UUID) (*entity.Engagement, error)
	SetWeeklyGoal(ctx context.Context, userID uuid.UUID, goal float64) error
	SetDigestEnabled(ctx context.Context, userID uuid.UUID, on bool) error
	SetBoardAlerts(ctx context.Context, userID uuid.UUID, on bool) error

	// NewBoardCargo — грузы доски, добавленные после since (по возрастанию времени).
	NewBoardCargo(ctx context.Context, since time.Time, limit int) ([]*entity.BoardAd, error)
	// MatchRouteUsersForAd — водители, чьи активные маршруты подходят под груз с доски
	// и у кого не выключены уведомления о доске.
	MatchRouteUsersForAd(ctx context.Context, a *entity.BoardAd, limit int) ([]uuid.UUID, error)

	// DriverTrust — проверены ли права и сколько выполнено перевозок (driverID — профиль водителя).
	DriverTrust(ctx context.Context, driverID uuid.UUID) (entity.DriverTrust, error)
	// CountOnlineNear — водители со свежими координатами в радиусе от точки.
	CountOnlineNear(ctx context.Context, lat, lng, radiusKm float64, fresh time.Duration) (int, error)
	// MedianAcceptMinutes — медиана минут от создания заявки до принятия водителем;
	// region пустой — по всем заявкам. n — на скольких заявках посчитано.
	MedianAcceptMinutes(ctx context.Context, region string, since time.Time) (minutes float64, n int, err error)
	// Документы водителей для админки.
	ListDocuments(ctx context.Context, status string, limit int) ([]entity.AdminDocument, error)
	// SetDocumentStatus — verified|rejected; возвращает пользователя-водителя и тип документа.
	SetDocumentStatus(ctx context.Context, id uuid.UUID, status string) (driverUserID uuid.UUID, docType string, err error)

	// ClaimDigest помечает сводку за день отправленной; false — уже отправлена или выключена.
	ClaimDigest(ctx context.Context, userID uuid.UUID, day time.Time) (bool, error)
}
