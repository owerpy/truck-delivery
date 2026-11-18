package entity

import (
	"time"

	"github.com/google/uuid"
)

// RouteSubscription — «мой маршрут» водителя или автопарка. Новые заявки,
// подходящие под маршрут, сразу приходят уведомлением. Пустое поле — «любое».
type RouteSubscription struct {
	ID          uuid.UUID
	UserID      uuid.UUID
	FromCountry string
	FromRegion  string
	ToCountry   string
	ToRegion    string
	VehicleType string
	IsActive    bool
	CreatedAt   time.Time
}

// Matches — подходит ли заявка под маршрут (та же логика, что в SQL).
func (s *RouteSubscription) Matches(o *Order) bool {
	if !s.IsActive {
		return false
	}
	eq := func(want, got string) bool { return want == "" || want == got }
	return eq(s.FromCountry, o.FromCountry) && eq(s.FromRegion, o.FromRegion) &&
		eq(s.ToCountry, o.ToCountry) && eq(s.ToRegion, o.ToRegion) &&
		eq(s.VehicleType, string(o.VehicleTypeReq))
}

// TripEarning — завершённый рейс водителя с суммой и временем завершения.
type TripEarning struct {
	OrderID     uuid.UUID
	DriverID    uuid.UUID
	FromCountry string
	FromRegion  string
	ToCountry   string
	ToRegion    string
	Amount      float64
	CompletedAt time.Time
}

// CustomerOrderRow — заявка заказчика для отчёта и частых маршрутов.
type CustomerOrderRow struct {
	OrderID     uuid.UUID
	Status      OrderStatus
	FromCountry string
	FromRegion  string
	ToCountry   string
	ToRegion    string
	VehicleType string
	WeightKg    float64
	VolumeM3    float64
	CargoDesc   string
	TotalCost   float64
	DriverID    *uuid.UUID
	CreatedAt   time.Time
}

// FavoriteDriver — постоянный водитель заказчика.
type FavoriteDriver struct {
	DriverID  uuid.UUID
	UserID    uuid.UUID
	FullName  string
	Phone     string
	CreatedAt time.Time
}

// Engagement — настройки удержания пользователя.
type Engagement struct {
	UserID        uuid.UUID
	WeeklyGoalUZS float64
	DigestEnabled bool
	DigestSentOn  *time.Time
	BoardAlerts   bool // грузы с доски по маршрутам
}

// DriverTrust — признаки надёжности водителя для заказчика.
type DriverTrust struct {
	Verified bool // права проверены администратором и не просрочены
	Trips    int  // выполненных перевозок в приложении
}

// MarketStats — что видит заказчик, пока заявка в поиске.
type MarketStats struct {
	OnlineNear       int // водителей на линии рядом с местом загрузки (координаты за 30 минут)
	Watching         int // водителей, у кого это направление в «Моих маршрутах»
	TypicalAcceptMin int // обычно откликаются за столько минут (медиана за 30 дней), 0 — данных мало
}

// AdminDocument — документ водителя в очереди на проверку.
type AdminDocument struct {
	DriverDocument
	DriverUserID uuid.UUID
	DriverName   string
	DriverPhone  string
}
