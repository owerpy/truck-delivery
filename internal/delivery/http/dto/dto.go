package dto

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/truck-delivery/platform/pkg/logger"
	"go.uber.org/zap"
)

// ─── Generic response helpers ─────────────────────────────────────────────────

func OK(c *gin.Context, data any) {
	c.JSON(http.StatusOK, gin.H{"data": data})
}

func Created(c *gin.Context, data any) {
	c.JSON(http.StatusCreated, gin.H{"data": data})
}

func NoContent(c *gin.Context) {
	c.Status(http.StatusNoContent)
}

func Fail(c *gin.Context, status int, msg string) {
	c.JSON(status, gin.H{"error": msg})
}

func BadRequest(c *gin.Context, msg string) { Fail(c, http.StatusBadRequest, msg) }
func Unauthorized(c *gin.Context)           { Fail(c, http.StatusUnauthorized, "unauthorized") }
func Forbidden(c *gin.Context)              { Fail(c, http.StatusForbidden, "forbidden") }
func NotFound(c *gin.Context)               { Fail(c, http.StatusNotFound, "not found") }

// Internal логирует детали внутрь и наружу отдаёт обобщённое сообщение
// (без SQL/стека), чтобы не утекали внутренние детали.
//
// Раньше наружу уходило «internal server error»: человек видел английскую
// техническую строку, по которой непонятно ни что случилось, ни как об этом
// рассказать. Теперь отдаём понятный текст и короткий код обращения — тот же
// код пишется в лог, поэтому по скриншоту пользователя можно найти причину:
//
//	docker compose logs backend | grep <код>
func Internal(c *gin.Context, err error) {
	ref := errorRef()
	logger.Error("internal error",
		zap.String("ref", ref),
		zap.String("path", c.FullPath()),
		zap.String("method", c.Request.Method),
		zap.Error(err),
	)
	// Код обращения отдаём и заголовком: его видно в любой отладке,
	// даже когда тело ответа не показывают.
	c.Header("X-Error-Ref", ref)
	c.JSON(http.StatusInternalServerError, gin.H{
		"error": "На сервере что-то пошло не так. Попробуйте ещё раз, " +
			"а если повторится — сообщите код " + ref,
		"code": "internal",
		"ref":  ref,
	})
}

// errorRef — короткий код обращения. Шесть символов: достаточно, чтобы найти
// запись в логах за сутки, и достаточно мало, чтобы продиктовать по телефону.
func errorRef() string {
	return strings.ToLower(uuid.NewString()[:6])
}

// ─── Auth DTOs ────────────────────────────────────────────────────────────────

type SendOTPRequest struct {
	Phone string `json:"phone" binding:"required,min=9,max=20"`
	Role  string `json:"role"`
	// Channel — куда прислать код: "sms" или пусто (Telegram, если номер
	// связан с ботом, иначе SMS). Старые версии приложения поле не шлют.
	Channel string `json:"channel"`
}

type VerifyOTPRequest struct {
	Phone string `json:"phone" binding:"required"`
	Code  string `json:"code"  binding:"required,len=6"`
	Role  string `json:"role"`
	// Пароль требуется только для входа администратора: одного кода мало,
	// потому что код сейчас тестовый и одинаковый для всех.
	Password string `json:"password"`
}

type RegisterCustomerRequest struct {
	Phone       string  `json:"phone"        binding:"required"`
	FullName    string  `json:"full_name"    binding:"required"`
	CompanyName *string `json:"company_name"`
	Region      string  `json:"region"       binding:"required"`
	UserType    string  `json:"user_type"    binding:"required,oneof=individual legal"`
}

type RegisterDriverRequest struct {
	Phone       string  `json:"phone"        binding:"required"`
	FullName    string  `json:"full_name"    binding:"required"`
	Region      string  `json:"region"       binding:"required"`
	LicenseNo   string  `json:"license_no"   binding:"required"`
	VehicleType string  `json:"vehicle_type" binding:"required"`
	CapacityKg  float64 `json:"capacity_kg"  binding:"required,gt=0"`
	VolumeM3    float64 `json:"volume_m3"    binding:"required,gt=0"`
	PlateNumber string  `json:"plate_number" binding:"required"`
	Model       string  `json:"model"        binding:"required"`
}

type RegisterFleetOwnerRequest struct {
	Phone       string `json:"phone"        binding:"required"`
	FullName    string `json:"full_name"    binding:"required"`
	CompanyName string `json:"company_name" binding:"required"`
	Region      string `json:"region"       binding:"required"`
}

type TokenResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
}

type RefreshRequest struct {
	RefreshToken string `json:"refresh_token" binding:"required"`
}

// ─── Order DTOs ───────────────────────────────────────────────────────────────

// WaypointDTO — одна остановка маршрута (страна + область + комментарий).
type WaypointDTO struct {
	Country string `json:"country"`
	Region  string `json:"region"`
	Comment string `json:"comment"`
}

type CreateOrderRequest struct {
	LoadAddress    string        `json:"load_address"    binding:"required"`
	UnloadAddress  string        `json:"unload_address"  binding:"required"`
	FromCountry    string        `json:"from_country"`
	FromRegion     string        `json:"from_region"`
	ToCountry      string        `json:"to_country"`
	ToRegion       string        `json:"to_region"`
	Waypoints      []WaypointDTO `json:"waypoints"`
	CargoDesc      string        `json:"cargo_desc"`
	WeightKg       float64       `json:"weight_kg"       binding:"required,gt=0"`
	VolumeM3       float64       `json:"volume_m3"       binding:"required,gt=0"`
	VehicleTypeReq string        `json:"vehicle_type"    binding:"required"`
	DeliveryType   string        `json:"delivery_type"   binding:"required,oneof=local international"`
	ScheduledAt    *string       `json:"scheduled_at"`
	// Цена заказчика за рейс, сум. Пусто или 0 — цена по тарифу.
	PriceUZS float64 `json:"price_uzs" binding:"gte=0"`
	// Договорная: цену не ставим, о ней договорятся с водителем.
	PriceNegotiable bool `json:"price_negotiable"`
	// Разослать заявку постоянным водителям первыми (по умолчанию — да).
	NotifyFavorites *bool `json:"notify_favorites"`
}

type OrderResponse struct {
	ID                  string             `json:"id"`
	OrderNumber         string             `json:"order_number"`
	CustomerID          string             `json:"customer_id"`
	AssignedDriverID    *string            `json:"assigned_driver_id"`
	FromCountry         string             `json:"from_country"`
	FromRegion          string             `json:"from_region"`
	ToCountry           string             `json:"to_country"`
	ToRegion            string             `json:"to_region"`
	LoadAddress         string             `json:"load_address"`
	UnloadAddress       string             `json:"unload_address"`
	CargoDesc           string             `json:"cargo_desc"`
	WeightKg            float64            `json:"weight_kg"`
	VolumeM3            float64            `json:"volume_m3"`
	VehicleType         string             `json:"vehicle_type"`
	DeliveryType        string             `json:"delivery_type"`
	ScheduledAt         *string            `json:"scheduled_at"`
	Status              string             `json:"status"`
	TotalCost           *float64           `json:"total_cost"`
	DistanceKm          float64            `json:"distance_km,omitempty"` // по дорогам, через все точки
	WaitingMinutes      int                `json:"waiting_minutes"`
	WaitingSurchargeUzs float64            `json:"waiting_surcharge_uzs"`
	CreatedAt           string             `json:"created_at"`
	Waypoints           []WaypointDTO      `json:"waypoints"`
	Driver              *OrderDriverInfo   `json:"driver"`
	Customer            *OrderCustomerInfo `json:"customer"`
	// Бронь: pending — водитель взял, заказчик ещё не подтвердил.
	ConfirmState  string   `json:"confirm_state"`
	OfferedPrice  *float64 `json:"offered_price"`  // цена, предложенная водителем
	ReservedUntil *string  `json:"reserved_until"` // до когда ждём ответа заказчика
	// Заявка давно в поиске: спрашиваем заказчика, нужна ли она ещё.
	AskStill bool `json:"ask_still,omitempty"`
}

// OrderDriverInfo — данные назначенного водителя (для экрана заказчика).
type OrderDriverInfo struct {
	Name        string  `json:"name"`
	Phone       string  `json:"phone"`
	PlateNumber string  `json:"plate_number"`
	Model       string  `json:"model"`
	Rating      float64 `json:"rating"`
	Verified    bool    `json:"verified"`   // права проверены администратором
	TripsDone   int     `json:"trips_done"` // выполненных перевозок
	VehicleType string  `json:"vehicle_type"`
	CapacityKg  float64 `json:"capacity_kg"`
}

// OrderCustomerInfo — данные заказчика (для экрана водителя).
type OrderCustomerInfo struct {
	Name  string `json:"name"`
	Phone string `json:"phone"`
}

// ─── Rating DTOs ──────────────────────────────────────────────────────────────

type RateDriverRequest struct {
	OrderID string `json:"order_id"  binding:"required,uuid"`
	Score   int    `json:"score"     binding:"required,min=1,max=5"`
	Comment string `json:"comment"`
}

type RatingResponse struct {
	ID        string `json:"id"`
	OrderID   string `json:"order_id"`
	DriverID  string `json:"driver_id"`
	Score     int    `json:"score"`
	Comment   string `json:"comment"`
	CreatedAt string `json:"created_at"`
}

type RatingSummaryResponse struct {
	DriverID     string  `json:"driver_id"`
	Average      float64 `json:"average"`
	TotalRatings int     `json:"total_ratings"`
}
