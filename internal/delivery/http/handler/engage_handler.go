package handler

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/truck-delivery/platform/internal/delivery/http/dto"
	"github.com/truck-delivery/platform/internal/delivery/http/middleware"
	"github.com/truck-delivery/platform/internal/domain/entity"
	domainerrors "github.com/truck-delivery/platform/internal/domain/errors"
	"github.com/truck-delivery/platform/internal/domain/repository"
	engageUC "github.com/truck-delivery/platform/internal/usecase/engage"
	orderUC "github.com/truck-delivery/platform/internal/usecase/order"
)

// EngageHandler — мои маршруты, обратный груз, заработок и цель, постоянные
// водители, частые маршруты, повтор заявки, отчёт за месяц.
type EngageHandler struct {
	svc        *engageUC.Service
	orders     orderUC.UseCase
	driverRepo repository.DriverRepository
}

func NewEngageHandler(svc *engageUC.Service, orders orderUC.UseCase, dr repository.DriverRepository) *EngageHandler {
	return &EngageHandler{svc: svc, orders: orders, driverRepo: dr}
}

// userErr — ошибки ввода показываем пользователю как есть, остальное — 500.
func (h *EngageHandler) userErr(c *gin.Context, err error) {
	switch {
	case errors.Is(err, engageUC.ErrTooManyRoutes), errors.Is(err, engageUC.ErrEmptyRoute),
		errors.Is(err, engageUC.ErrUnknownRegion), errors.Is(err, engageUC.ErrUnknownCountry),
		errors.Is(err, engageUC.ErrUnknownVehicle), errors.Is(err, engageUC.ErrNotWorkedWith),
		errors.Is(err, engageUC.ErrBadGoal), errors.Is(err, engageUC.ErrBadDocStatus):
		dto.BadRequest(c, err.Error())
	case domainerrors.Is(err, domainerrors.ErrNotFound):
		dto.NotFound(c)
	case domainerrors.Is(err, domainerrors.ErrForbidden):
		dto.Forbidden(c)
	default:
		dto.Internal(c, err)
	}
}

type routeDTO struct {
	ID          string `json:"id"`
	FromCountry string `json:"from_country"`
	FromRegion  string `json:"from_region"`
	ToCountry   string `json:"to_country"`
	ToRegion    string `json:"to_region"`
	VehicleType string `json:"vehicle_type"`
	IsActive    bool   `json:"is_active"`
	Title       string `json:"title"`
}

func toRouteDTO(r *entity.RouteSubscription) routeDTO {
	title := engageUC.Place(r.FromCountry, r.FromRegion) + " → " + engageUC.Place(r.ToCountry, r.ToRegion)
	if r.VehicleType != "" {
		title += " · " + engageUC.VehicleLabel(r.VehicleType)
	}
	return routeDTO{ID: r.ID.String(), FromCountry: r.FromCountry, FromRegion: r.FromRegion, ToCountry: r.ToCountry,
		ToRegion: r.ToRegion, VehicleType: r.VehicleType, IsActive: r.IsActive, Title: title}
}

// GET /me/routes
func (h *EngageHandler) ListRoutes(c *gin.Context) {
	list, err := h.svc.ListRoutes(c.Request.Context(), middleware.MustUserID(c))
	if err != nil {
		h.userErr(c, err)
		return
	}
	out := make([]routeDTO, 0, len(list))
	for _, r := range list {
		out = append(out, toRouteDTO(r))
	}
	eng, _ := h.svc.GetEngagement(c.Request.Context(), middleware.MustUserID(c))
	digest, board := true, true
	if eng != nil {
		digest, board = eng.DigestEnabled, eng.BoardAlerts
	}
	dto.OK(c, gin.H{"routes": out, "max": engageUC.MaxRoutes, "digest_enabled": digest, "board_alerts": board})
}

// POST /me/routes
func (h *EngageHandler) AddRoute(c *gin.Context) {
	var in engageUC.RouteInput
	if err := c.ShouldBindJSON(&in); err != nil {
		dto.BadRequest(c, err.Error())
		return
	}
	r, err := h.svc.AddRoute(c.Request.Context(), middleware.MustUserID(c), in)
	if err != nil {
		h.userErr(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"data": toRouteDTO(r)})
}

// PATCH /me/routes/:id {is_active}
func (h *EngageHandler) SetRouteActive(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		dto.BadRequest(c, "invalid route id")
		return
	}
	var req struct {
		IsActive bool `json:"is_active"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		dto.BadRequest(c, err.Error())
		return
	}
	if err := h.svc.SetRouteActive(c.Request.Context(), middleware.MustUserID(c), id, req.IsActive); err != nil {
		h.userErr(c, err)
		return
	}
	dto.NoContent(c)
}

// DELETE /me/routes/:id
func (h *EngageHandler) DeleteRoute(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		dto.BadRequest(c, "invalid route id")
		return
	}
	if err := h.svc.DeleteRoute(c.Request.Context(), middleware.MustUserID(c), id); err != nil {
		h.userErr(c, err)
		return
	}
	dto.NoContent(c)
}

// PATCH /me/digest {enabled} — утренняя сводка вкл/выкл
func (h *EngageHandler) SetDigest(c *gin.Context) {
	var req struct {
		Enabled bool `json:"enabled"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		dto.BadRequest(c, err.Error())
		return
	}
	if err := h.svc.SetDigest(c.Request.Context(), middleware.MustUserID(c), req.Enabled); err != nil {
		h.userErr(c, err)
		return
	}
	dto.NoContent(c)
}

// PATCH /me/board-alerts {enabled} — грузы с доски по маршрутам вкл/выкл
func (h *EngageHandler) SetBoardAlerts(c *gin.Context) {
	var req struct {
		Enabled bool `json:"enabled"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		dto.BadRequest(c, err.Error())
		return
	}
	if err := h.svc.SetBoardAlerts(c.Request.Context(), middleware.MustUserID(c), req.Enabled); err != nil {
		h.userErr(c, err)
		return
	}
	dto.NoContent(c)
}

// GET /admin/documents?status=pending — документы водителей на проверку
func (h *EngageHandler) AdminListDocuments(c *gin.Context) {
	docs, err := h.svc.ListDocuments(c.Request.Context(), c.Query("status"), 300)
	if err != nil {
		h.userErr(c, err)
		return
	}
	out := make([]gin.H, 0, len(docs))
	for _, d := range docs {
		var expiry, file *string
		if d.ExpiryDate != nil {
			s := d.ExpiryDate.Format("2006-01-02")
			expiry = &s
		}
		file = d.FileURL
		out = append(out, gin.H{
			"id": d.ID, "driver_user_id": d.DriverUserID, "driver_name": d.DriverName, "driver_phone": d.DriverPhone,
			"doc_type": d.DocType, "doc_number": d.DocNumber, "expiry_date": expiry, "file_url": file,
			"status": d.Status, "expired": d.ExpiryDate != nil && d.ExpiryDate.Before(time.Now().Truncate(24*time.Hour)),
			"created_at": d.CreatedAt,
		})
	}
	dto.OK(c, out)
}

// PATCH /admin/documents/:id {status: verified|rejected}
func (h *EngageHandler) AdminReviewDocument(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		dto.BadRequest(c, "invalid document id")
		return
	}
	var req struct {
		Status string `json:"status"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		dto.BadRequest(c, err.Error())
		return
	}
	if err := h.svc.ReviewDocument(c.Request.Context(), id, req.Status); err != nil {
		h.userErr(c, err)
		return
	}
	dto.NoContent(c)
}

// GET /orders/:id/return-loads — обратный груз для рейса водителя
func (h *EngageHandler) ReturnLoads(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		dto.BadRequest(c, "invalid order id")
		return
	}
	userID, role := middleware.MustUserID(c), middleware.MustRole(c)
	order, err := h.orders.GetByID(c.Request.Context(), id, userID, role)
	if err != nil {
		h.userErr(c, err)
		return
	}
	loads, err := h.svc.ReturnLoads(c.Request.Context(), order, c.Query("home_region"), 30)
	if err != nil {
		h.userErr(c, err)
		return
	}
	type item struct {
		dto.OrderResponse
		PickupKm int  `json:"pickup_km"`
		GoesHome bool `json:"goes_home"`
	}
	out := make([]item, 0, len(loads))
	home := 0
	for _, l := range loads {
		if l.GoesHome {
			home++
		}
		out = append(out, item{OrderResponse: mapOrder(l.Order), PickupKm: l.PickupKm, GoesHome: l.GoesHome})
	}
	dto.OK(c, gin.H{
		"from_region": order.ToRegion, "home_region": order.FromRegion,
		"title":  engageUC.Place(order.ToCountry, order.ToRegion) + " и рядом",
		"orders": out, "goes_home": home,
	})
}

// GET /drivers/me/earnings
func (h *EngageHandler) DriverEarnings(c *gin.Context) {
	e, err := h.svc.DriverEarnings(c.Request.Context(), middleware.MustUserID(c))
	if err != nil {
		h.userErr(c, err)
		return
	}
	dto.OK(c, e)
}

// PUT /me/goal {weekly_goal_uzs}
func (h *EngageHandler) SetGoal(c *gin.Context) {
	var req struct {
		WeeklyGoal float64 `json:"weekly_goal_uzs"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		dto.BadRequest(c, err.Error())
		return
	}
	if err := h.svc.SetWeeklyGoal(c.Request.Context(), middleware.MustUserID(c), req.WeeklyGoal); err != nil {
		h.userErr(c, err)
		return
	}
	dto.NoContent(c)
}

// GET /fleet/earnings
func (h *EngageHandler) FleetEarnings(c *gin.Context) {
	e, err := h.svc.FleetEarnings(c.Request.Context(), middleware.MustUserID(c))
	if err != nil {
		h.userErr(c, err)
		return
	}
	dto.OK(c, e)
}

// GET /me/favorite-drivers
func (h *EngageHandler) FavoriteDrivers(c *gin.Context) {
	fav, recent, err := h.svc.FavoriteDrivers(c.Request.Context(), middleware.MustUserID(c))
	if err != nil {
		h.userErr(c, err)
		return
	}
	if fav == nil {
		fav = []engageUC.FavoriteDriverInfo{}
	}
	if recent == nil {
		recent = []engageUC.FavoriteDriverInfo{}
	}
	dto.OK(c, gin.H{"favorites": fav, "recent": recent})
}

// POST /me/favorite-drivers {driver_id}
func (h *EngageHandler) AddFavorite(c *gin.Context) {
	var req struct {
		DriverID string `json:"driver_id" binding:"required,uuid"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		dto.BadRequest(c, err.Error())
		return
	}
	if err := h.svc.AddFavorite(c.Request.Context(), middleware.MustUserID(c), uuid.MustParse(req.DriverID)); err != nil {
		h.userErr(c, err)
		return
	}
	dto.NoContent(c)
}

// DELETE /me/favorite-drivers/:id
func (h *EngageHandler) RemoveFavorite(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		dto.BadRequest(c, "invalid driver id")
		return
	}
	if err := h.svc.RemoveFavorite(c.Request.Context(), middleware.MustUserID(c), id); err != nil {
		h.userErr(c, err)
		return
	}
	dto.NoContent(c)
}

// GET /me/frequent-routes
func (h *EngageHandler) FrequentRoutes(c *gin.Context) {
	list, err := h.svc.FrequentRoutes(c.Request.Context(), middleware.MustUserID(c))
	if err != nil {
		h.userErr(c, err)
		return
	}
	if list == nil {
		list = []engageUC.FrequentRoute{}
	}
	dto.OK(c, list)
}

// GET /me/report?month=YYYY-MM
func (h *EngageHandler) MonthlyReport(c *gin.Context) {
	r, err := h.svc.MonthlyReport(c.Request.Context(), middleware.MustUserID(c), middleware.MustRole(c), c.Query("month"))
	if err != nil {
		if _, perr := time.Parse("2006-01", c.Query("month")); c.Query("month") != "" && perr != nil {
			dto.BadRequest(c, "month: формат YYYY-MM")
			return
		}
		h.userErr(c, err)
		return
	}
	dto.OK(c, r)
}

// POST /orders/:id/repeat {scheduled_at?, notify_favorites?} — повтор заявки в одно касание
func (h *EngageHandler) RepeatOrder(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		dto.BadRequest(c, "invalid order id")
		return
	}
	var req struct {
		ScheduledAt     *string `json:"scheduled_at"`
		NotifyFavorites *bool   `json:"notify_favorites"`
	}
	_ = c.ShouldBindJSON(&req)
	customerID := middleware.MustUserID(c)
	old, err := h.orders.GetByID(c.Request.Context(), id, customerID, entity.RoleCustomer)
	if err != nil {
		h.userErr(c, err)
		return
	}
	in := orderUC.CreateInput{
		CustomerID: customerID, LoadAddress: old.LoadAddress, UnloadAddress: old.UnloadAddress,
		FromCountry: old.FromCountry, FromRegion: old.FromRegion, ToCountry: old.ToCountry, ToRegion: old.ToRegion,
		CargoDesc: old.CargoDescription, WeightKg: old.WeightKg, VolumeM3: old.VolumeM3,
		VehicleTypeReq: old.VehicleTypeReq, DeliveryType: old.DeliveryType,
		// Была без цены – повторяем тоже договорной, а не по тарифу.
		Negotiable: old.TotalCost == nil,
	}
	if req.ScheduledAt != nil && *req.ScheduledAt != "" {
		t, perr := time.Parse(time.RFC3339, *req.ScheduledAt)
		if perr != nil {
			dto.BadRequest(c, "invalid scheduled_at format, use RFC3339")
			return
		}
		in.ScheduledAt = &t
	}
	for i, w := range old.Waypoints {
		in.Waypoints = append(in.Waypoints, entity.OrderWaypoint{Seq: i, Country: w.Country, Region: w.Region, Comment: w.Comment})
	}
	order, err := h.orders.Create(c.Request.Context(), in)
	if err != nil {
		dto.Internal(c, err)
		return
	}
	notifyFav := req.NotifyFavorites == nil || *req.NotifyFavorites
	go h.svc.OnOrderCreated(context.Background(), order, notifyFav)
	c.JSON(http.StatusCreated, gin.H{"data": mapOrder(order)})
}
