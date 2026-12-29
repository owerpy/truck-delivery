package repository

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/truck-delivery/platform/internal/domain/entity"
)

// ─── Order ───────────────────────────────────────────────────────────────────

type OrderRepository interface {
	GetActiveIDByDriver(ctx context.Context, driverProfileID uuid.UUID) (*uuid.UUID, error)
	Create(ctx context.Context, order *entity.Order) error
	GetByID(ctx context.Context, id uuid.UUID) (*entity.Order, error)
	Update(ctx context.Context, order *entity.Order) error
	List(ctx context.Context, filter OrderFilter) ([]*entity.Order, int64, error)
	ActiveByDriverIDs(ctx context.Context, driverIDs []uuid.UUID) (map[uuid.UUID]*entity.Order, error)
	ActiveOrdersByDriverID(ctx context.Context, driverID uuid.UUID) ([]*entity.Order, error)
	CompletedCountByDriverIDsInMonth(ctx context.Context, driverIDs []uuid.UUID, ref time.Time) (int, error)
	LogStatusChange(ctx context.Context, orderID uuid.UUID, from, to entity.OrderStatus) error
	CountToday(ctx context.Context) (int64, error)

	// Бронь с подтверждением.
	ReserveDriver(ctx context.Context, orderID, driverID uuid.UUID, offered *float64, until time.Time) (bool, error)
	MarkDeclined(ctx context.Context, orderID, driverID uuid.UUID) error
	IsDeclined(ctx context.Context, orderID, driverID uuid.UUID) (bool, error)
	ExpiredReservations(ctx context.Context, now time.Time) ([]*entity.Order, error)
}

type OrderFilter struct {
	CustomerID    *uuid.UUID
	DriverID      *uuid.UUID
	Status        *entity.OrderStatus
	Type          *entity.DeliveryType
	FromCountry   *string
	FromRegion    *string
	ToCountry     *string
	ToRegion      *string
	VehicleType   *entity.VehicleType
	ScheduledDate *time.Time
	Limit         int
	Offset        int
}

// ─── Assignment ───────────────────────────────────────────────────────────────

type AssignmentRepository interface {
	Create(ctx context.Context, a *entity.Assignment) error
	GetByID(ctx context.Context, id uuid.UUID) (*entity.Assignment, error)
	GetActiveByOrderID(ctx context.Context, orderID uuid.UUID) (*entity.Assignment, error)
	Update(ctx context.Context, a *entity.Assignment) error

	// GetExpiredPending — pending assignments старше OfferTimeoutSeconds
	GetExpiredPending(ctx context.Context) ([]*entity.Assignment, error)

	// CountRejectionsByOrder — количество отказов по заявке
	CountRejectionsByOrder(ctx context.Context, orderID uuid.UUID) (int, error)
}

// ─── Geolocation ─────────────────────────────────────────────────────────────

type GeoRepository interface {
	SaveSnapshot(ctx context.Context, snap *entity.LocationSnapshot) error
	GetLatestByDriverID(ctx context.Context, driverID uuid.UUID) (*entity.LocationSnapshot, error)
	GetLatestByOrderID(ctx context.Context, orderID uuid.UUID) (*entity.LocationSnapshot, error)
	GetAllRecentLocations(ctx context.Context, since time.Time) ([]*entity.LocationSnapshot, error)
	GetStaleActiveDrivers(ctx context.Context, staleAfter time.Duration) ([]entity.StaleDriver, error)
	NearbyDrivers(ctx context.Context, lat, lng, radiusKm float64, freshFor time.Duration) ([]entity.NearbyDriver, error)
	DeleteOlderThan(ctx context.Context, before time.Time) error
}

// ─── Rating ───────────────────────────────────────────────────────────────────

type RatingRepository interface {
	Create(ctx context.Context, r *entity.Rating) error
	GetByOrderID(ctx context.Context, orderID uuid.UUID) (*entity.Rating, error)
	GetSummaryByDriverID(ctx context.Context, driverID uuid.UUID) (*entity.DriverRatingSummary, error)
	GetSummariesByDriverIDs(ctx context.Context, driverIDs []uuid.UUID) (map[uuid.UUID]*entity.DriverRatingSummary, error)
	ExistsByOrderID(ctx context.Context, orderID uuid.UUID) (bool, error)
	GetByCustomer(ctx context.Context, customerID uuid.UUID) ([]*entity.Rating, error)
	GetByDriver(ctx context.Context, driverID uuid.UUID) ([]*entity.Rating, error)
}

// ─── Tariff ───────────────────────────────────────────────────────────────────

type TariffRepository interface {
	Create(ctx context.Context, t *entity.Tariff) error
	GetByID(ctx context.Context, id uuid.UUID) (*entity.Tariff, error)
	GetByRoute(ctx context.Context, fromRegion, toRegion string, vType entity.VehicleType) (*entity.Tariff, error)
	Update(ctx context.Context, t *entity.Tariff) error
	List(ctx context.Context) ([]*entity.Tariff, error)
}

// ─── OTP ──────────────────────────────────────────────────────────────────────

type OTPRepository interface {
	Create(ctx context.Context, otp *entity.OTP) error
	GetLatestByPhone(ctx context.Context, phone string) (*entity.OTP, error)
	MarkUsed(ctx context.Context, id uuid.UUID) error
	DeleteExpired(ctx context.Context, before time.Time) error
}

// ─── Fleet ────────────────────────────────────────────────────────────────────

type FleetRepository interface {
	Create(ctx context.Context, fleet *entity.Fleet) error
	GetByID(ctx context.Context, id uuid.UUID) (*entity.Fleet, error)
	GetByOwnerID(ctx context.Context, ownerID uuid.UUID) (*entity.Fleet, error)
	AddDriver(ctx context.Context, member *entity.FleetMember) error
	RemoveDriver(ctx context.Context, fleetID, driverID uuid.UUID) error
	AddVehicle(ctx context.Context, member *entity.FleetMember) error
	GetDrivers(ctx context.Context, fleetID uuid.UUID) ([]*entity.DriverProfile, error)
	GetVehicles(ctx context.Context, fleetID uuid.UUID) ([]*entity.Vehicle, error)
}

// ─── Vehicle ──────────────────────────────────────────────────────────────────

type VehicleRepository interface {
	Create(ctx context.Context, v *entity.Vehicle) error
	GetByID(ctx context.Context, id uuid.UUID) (*entity.Vehicle, error)
	GetByPlate(ctx context.Context, plate string) (*entity.Vehicle, error)
	GetByDriverID(ctx context.Context, driverID uuid.UUID) ([]*entity.Vehicle, error)
	GetByDriverIDs(ctx context.Context, driverIDs []uuid.UUID) (map[uuid.UUID][]*entity.Vehicle, error)
	Update(ctx context.Context, v *entity.Vehicle) error
}

// DocumentRepository — документы водителя.
type DocumentRepository interface {
	Create(ctx context.Context, d *entity.DriverDocument) error
	ListByDriver(ctx context.Context, driverID uuid.UUID) ([]*entity.DriverDocument, error)
}

// SupportRepository — обращения в поддержку.
type SupportRepository interface {
	Create(ctx context.Context, t *entity.SupportTicket) error
	GetByID(ctx context.Context, id uuid.UUID) (*entity.SupportTicket, error)
	ListByUser(ctx context.Context, userID uuid.UUID) ([]*entity.SupportTicket, error)
	ListAll(ctx context.Context, limit, offset int) ([]*entity.SupportTicket, error)
	Update(ctx context.Context, t *entity.SupportTicket) error
	// AddMessage добавляет сообщение в переписку и ставит обращению статус (пустой — не менять).
	AddMessage(ctx context.Context, ticketID uuid.UUID, fromAdmin bool, body, status string) (*entity.SupportMessage, error)
	SetStatus(ctx context.Context, ticketID uuid.UUID, status string) error
	// AttachMessages подставляет переписку каждому обращению из списка.
	AttachMessages(ctx context.Context, tickets []*entity.SupportTicket) error
}

// TelegramRepository — контакты из бота и привязка telegram_id.
type TelegramRepository interface {
	UpsertContact(ctx context.Context, telegramID int64, phone string) error
	GetPhoneByTelegramID(ctx context.Context, telegramID int64) (string, error)
	HasContactByPhone(ctx context.Context, phone string) bool
	SetUserTelegramID(ctx context.Context, userID uuid.UUID, telegramID int64) error
	GetUserByTelegramAndRole(ctx context.Context, telegramID int64, role entity.Role) (*entity.User, error)
	GetTelegramIDByUserID(ctx context.Context, userID uuid.UUID) (int64, bool)
	// GetTelegramIDByPhone — куда писать человеку, если он делился
	// номером с ботом. Нужно для отправки кода входа в Telegram.
	GetTelegramIDByPhone(ctx context.Context, phone string) (int64, bool)
}

// BoardRepository — доска объявлений (внешние объявления из TG-каналов).
type BoardRepository interface {
	CreateAd(ctx context.Context, a *entity.BoardAd) error
	ListAds(ctx context.Context, f entity.BoardFilter) ([]*entity.BoardAd, error)
	// ListAdsInCorridor — объявления внутри набора областей: нужно для
	// подбора цепочки, где лента последних 300 объявлений покрыла бы
	// только пару часов.
	ListAdsInCorridor(ctx context.Context, regions []string, vehicleType string, since time.Time, limit int) ([]*entity.BoardAd, error)
	GetAd(ctx context.Context, id uuid.UUID) (*entity.BoardAd, error)
	// ListAdsSince — объявления, добавленные после since, от старых к новым.
	ListAdsSince(ctx context.Context, since time.Time, limit int) ([]*entity.BoardAd, error)
	// UpdateAdParsed — исправить всё, что разобрано из текста.
	UpdateAdParsed(ctx context.Context, a *entity.BoardAd) error
	// AddAdPart — ещё один груз из того же поста. false – он уже есть.
	AddAdPart(ctx context.Context, a *entity.BoardAd) (bool, error)
	// HideRepeats прячет старые повторы: тот же телефон, маршрут и груз.
	HideRepeats(ctx context.Context) (int, error)
	DeleteOlderThan(ctx context.Context, before time.Time) (int64, error)
	ListChannels(ctx context.Context, onlyActive bool) ([]*entity.BoardChannel, error)
	AddChannel(ctx context.Context, channel, title string) (*entity.BoardChannel, error)
	SetChannelActive(ctx context.Context, id uuid.UUID, active bool) error
	DeleteChannel(ctx context.Context, id uuid.UUID) error
}
