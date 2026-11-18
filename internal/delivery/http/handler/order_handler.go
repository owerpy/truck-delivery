package handler

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/truck-delivery/platform/internal/delivery/http/dto"
	"github.com/truck-delivery/platform/internal/delivery/http/middleware"
	"github.com/truck-delivery/platform/internal/domain/entity"
	domainerrors "github.com/truck-delivery/platform/internal/domain/errors"
	"github.com/truck-delivery/platform/internal/domain/repository"
	notifUC "github.com/truck-delivery/platform/internal/usecase/notification"
	orderUC "github.com/truck-delivery/platform/internal/usecase/order"
	"github.com/truck-delivery/platform/pkg/pagination"
)

type OrderHandler struct {
	uc          orderUC.UseCase
	driverRepo  repository.DriverRepository
	userRepo    repository.UserRepository
	vehicleRepo repository.VehicleRepository
	ratingRepo  repository.RatingRepository
	notifUC     *notifUC.UseCase
	engage      EngageHooks
}

// EngageHooks — рассылка новой заявки по маршрутам и подсказка обратного груза.
type EngageHooks interface {
	OnOrderCreated(ctx context.Context, o *entity.Order, notifyFavorites bool) (int, int)
	SuggestReturnLoads(ctx context.Context, driverUserID uuid.UUID, o *entity.Order, event string) int
}

// TrustHooks — значок «Проверен», число рейсов и «рынок» для заказчика (engage.Service).
type TrustHooks interface {
	DriverTrust(ctx context.Context, driverID uuid.UUID) entity.DriverTrust
	Market(ctx context.Context, o *entity.Order) entity.MarketStats
}

// SetEngage подключает рассылку заявок водителям и подсказки обратного груза.
func (h *OrderHandler) SetEngage(e EngageHooks) *OrderHandler {
	h.engage = e
	return h
}

// suggestReturn — после принятия и доставки подсказываем водителю обратный груз.
func (h *OrderHandler) suggestReturn(orderID, driverUserID uuid.UUID, event string) {
	if h.engage == nil {
		return
	}
	go func() {
		ctx := context.Background()
		o, err := h.uc.GetByID(ctx, orderID, uuid.Nil, entity.RoleAdmin)
		if err == nil && o != nil {
			h.engage.SuggestReturnLoads(ctx, driverUserID, o, event)
		}
	}()
}

func NewOrderHandlerWithDriver(uc orderUC.UseCase, dr repository.DriverRepository, ur repository.UserRepository, vr repository.VehicleRepository, rr repository.RatingRepository, notif *notifUC.UseCase) *OrderHandler {
	return &OrderHandler{uc: uc, driverRepo: dr, userRepo: ur, vehicleRepo: vr, ratingRepo: rr, notifUC: notif}
}

// enrichOrder дополняет ответ данными заказчика и (если назначен) водителя.
func (h *OrderHandler) enrichOrder(c *gin.Context, order *entity.Order) dto.OrderResponse {
	resp := mapOrder(order)
	ctx := c.Request.Context()

	if h.userRepo != nil {
		if cust, err := h.userRepo.GetByID(ctx, order.CustomerID); err == nil {
			resp.Customer = &dto.OrderCustomerInfo{Name: cust.FullName, Phone: cust.Phone}
		}
	}

	if order.AssignedDriverID != nil && h.driverRepo != nil {
		if profile, err := h.driverRepo.GetByID(ctx, *order.AssignedDriverID); err == nil {
			info := &dto.OrderDriverInfo{}
			if h.userRepo != nil {
				if u, uerr := h.userRepo.GetByID(ctx, profile.UserID); uerr == nil {
					info.Name = u.FullName
					info.Phone = u.Phone
				}
			}
			if h.vehicleRepo != nil {
				if vs, verr := h.vehicleRepo.GetByDriverID(ctx, profile.ID); verr == nil && len(vs) > 0 {
					info.PlateNumber = vs[0].PlateNumber
					info.Model = vs[0].Model
				}
			}
			if h.ratingRepo != nil {
				if sum, rerr := h.ratingRepo.GetSummaryByDriverID(ctx, profile.ID); rerr == nil && sum != nil {
					info.Rating = sum.Average
				}
			}
			if t, ok := h.engage.(TrustHooks); ok {
				tr := t.DriverTrust(ctx, profile.ID)
				info.Verified, info.TripsDone = tr.Verified, tr.Trips
			}
			resp.Driver = info
		}
	}
	return resp
}

func (h *OrderHandler) Create(c *gin.Context) {
	var req dto.CreateOrderRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		dto.BadRequest(c, err.Error())
		return
	}
	customerID := middleware.MustUserID(c)
	var scheduledAt *time.Time
	if req.ScheduledAt != nil {
		t, err := time.Parse(time.RFC3339, *req.ScheduledAt)
		if err != nil {
			dto.BadRequest(c, "invalid scheduled_at format, use RFC3339")
			return
		}
		scheduledAt = &t
	}
	if vt := entity.VehicleType(req.VehicleTypeReq); !vt.Valid() {
		dto.BadRequest(c, "неизвестный тип кузова: "+req.VehicleTypeReq)
		return
	}
	in := orderUC.CreateInput{
		CustomerID:     customerID,
		LoadAddress:    req.LoadAddress,
		UnloadAddress:  req.UnloadAddress,
		FromCountry:    req.FromCountry,
		FromRegion:     req.FromRegion,
		ToCountry:      req.ToCountry,
		ToRegion:       req.ToRegion,
		CargoDesc:      req.CargoDesc,
		WeightKg:       req.WeightKg,
		VolumeM3:       req.VolumeM3,
		VehicleTypeReq: entity.VehicleType(req.VehicleTypeReq),
		DeliveryType:   entity.DeliveryType(req.DeliveryType),
		ScheduledAt:    scheduledAt,
	}
	for i, w := range req.Waypoints {
		in.Waypoints = append(in.Waypoints, entity.OrderWaypoint{
			Seq: i, Country: w.Country, Region: w.Region, Comment: w.Comment,
		})
	}
	order, err := h.uc.Create(c.Request.Context(), in)
	if err != nil {
		dto.Internal(c, err)
		return
	}
	// Новая заявка сразу уходит постоянным водителям и всем с подходящим маршрутом.
	if h.engage != nil {
		notifyFav := req.NotifyFavorites == nil || *req.NotifyFavorites
		go h.engage.OnOrderCreated(context.Background(), order, notifyFav)
	}
	c.JSON(http.StatusCreated, gin.H{"data": mapOrder(order)})
}

func (h *OrderHandler) List(c *gin.Context) {
	var pg pagination.Params
	_ = c.ShouldBindQuery(&pg)
	pg.Normalize()
	requesterID := middleware.MustUserID(c)
	role := middleware.MustRole(c)
	filter := repository.OrderFilter{Limit: pg.Limit, Offset: pg.Offset()}
	switch role {
	case entity.RoleCustomer:
		filter.CustomerID = &requesterID
	case entity.RoleDriver:
		qType := c.DefaultQuery("type", "available")
		if qType == "my" {
			if h.driverRepo != nil {
				profile, err := h.driverRepo.GetByUserID(c.Request.Context(), requesterID)
				if err == nil {
					filter.DriverID = &profile.ID
				} else {
					// Профиль не найден — не отдаём чужие заявки.
					empty := uuid.New()
					filter.DriverID = &empty
				}
			}
		} else {
			searching := entity.OrderStatusSearching
			filter.Status = &searching
		}
	case entity.RoleFleetOwner:
		// Владелец парка просматривает доступные заявки, чтобы назначить их
		// своим водителям (фильтры — те же, что у водителя).
		searching := entity.OrderStatusSearching
		filter.Status = &searching
	}
	// Доп. фильтры (используются водителем в списке доступных заявок)
	if fc := c.Query("from_country"); fc != "" {
		filter.FromCountry = &fc
	}
	if region := c.Query("region"); region != "" {
		filter.FromRegion = &region
	}
	if tc := c.Query("to_country"); tc != "" {
		filter.ToCountry = &tc
	}
	if tr := c.Query("to_region"); tr != "" {
		filter.ToRegion = &tr
	}
	if vt := c.Query("vehicle_type"); vt != "" {
		v := entity.VehicleType(vt)
		filter.VehicleType = &v
	}
	if d := c.Query("scheduled_date"); d != "" {
		if t, perr := time.Parse("2006-01-02", d); perr == nil {
			filter.ScheduledDate = &t
		}
	}

	orders, total, err := h.uc.List(c.Request.Context(), filter)
	if err != nil {
		dto.Internal(c, err)
		return
	}
	result := make([]dto.OrderResponse, 0, len(orders))
	for _, o := range orders {
		result = append(result, mapOrder(o))
	}
	dto.OK(c, gin.H{
		"orders":     result,
		"pagination": pagination.NewResponse(pg.Page, pg.Limit, total),
	})
}

func (h *OrderHandler) GetByID(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		dto.BadRequest(c, "invalid order id")
		return
	}
	requesterID := middleware.MustUserID(c)
	role := middleware.MustRole(c)
	order, err := h.uc.GetByID(c.Request.Context(), id, requesterID, role)
	if err != nil {
		if domainerrors.Is(err, domainerrors.ErrNotFound) {
			dto.NotFound(c)
			return
		}
		if domainerrors.Is(err, domainerrors.ErrForbidden) {
			dto.Forbidden(c)
			return
		}
		dto.Internal(c, err)
		return
	}
	dto.OK(c, h.enrichOrder(c, order))
}

// Market — GET /orders/:id/market: сколько водителей рядом на линии, у скольких это
// направление в маршрутах и за сколько минут обычно откликаются.
func (h *OrderHandler) Market(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		dto.BadRequest(c, "invalid order id")
		return
	}
	order, err := h.uc.GetByID(c.Request.Context(), id, middleware.MustUserID(c), middleware.MustRole(c))
	if err != nil {
		if domainerrors.Is(err, domainerrors.ErrNotFound) {
			dto.NotFound(c)
			return
		}
		if domainerrors.Is(err, domainerrors.ErrForbidden) {
			dto.Forbidden(c)
			return
		}
		dto.Internal(c, err)
		return
	}
	var m entity.MarketStats
	if t, ok := h.engage.(TrustHooks); ok {
		m = t.Market(c.Request.Context(), order)
	}
	dto.OK(c, gin.H{"online_near": m.OnlineNear, "watching": m.Watching, "typical_accept_min": m.TypicalAcceptMin})
}

// notifyCustomerByOrder шлёт push заказчику заявки (если уведомления включены).
func (h *OrderHandler) notifyCustomerByOrder(id uuid.UUID, title, body, typ string) {
	if h.notifUC == nil {
		return
	}
	order, _ := h.uc.GetByID(context.Background(), id, uuid.Nil, entity.RoleAdmin)
	if order == nil {
		return
	}
	go h.notifUC.NotifyUser(context.Background(), order.CustomerID, title, body,
		map[string]string{"order_id": id.String(), "type": typ})
}

func (h *OrderHandler) Cancel(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		dto.BadRequest(c, "invalid order id")
		return
	}
	role := middleware.MustRole(c)
	// Запоминаем назначенного водителя ДО отмены, чтобы уведомить его.
	var driverUserID uuid.UUID
	if pre, _ := h.uc.GetByID(context.Background(), id, uuid.Nil, entity.RoleAdmin); pre != nil && pre.AssignedDriverID != nil {
		if prof, derr := h.driverRepo.GetByID(context.Background(), *pre.AssignedDriverID); derr == nil && prof != nil {
			driverUserID = prof.UserID
		}
	}
	if err := h.uc.Cancel(c.Request.Context(), id, middleware.MustUserID(c), role); err != nil {
		if domainerrors.Is(err, domainerrors.ErrForbidden) {
			dto.Forbidden(c)
			return
		}
		dto.Internal(c, err)
		return
	}
	// Отменил заказчик, а водитель уже был назначен — предупредим водителя.
	if role == entity.RoleCustomer && driverUserID != uuid.Nil && h.notifUC != nil {
		go h.notifUC.NotifyUser(context.Background(), driverUserID,
			"Заявка отменена ❌", "Заказчик отменил заявку",
			map[string]string{"order_id": id.String(), "type": "order_cancelled"})
	}
	dto.NoContent(c)
}

func (h *OrderHandler) Accept(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		dto.BadRequest(c, "invalid order id")
		return
	}
	driverID := middleware.MustUserID(c)
	if err := h.uc.AcceptOrder(c.Request.Context(), id, driverID); err != nil {
		if domainerrors.Is(err, domainerrors.ErrDriverNotAvail) {
			dto.Fail(c, http.StatusConflict,
				"this order goes a different direction from your current trip")
			return
		}
		if domainerrors.Is(err, domainerrors.ErrInvalidTransition) {
			dto.Fail(c, http.StatusConflict, "order is no longer available")
			return
		}
		dto.Internal(c, err)
		return
	}
	if h.notifUC != nil {
		order, _ := h.uc.GetByID(c.Request.Context(), id, driverID, middleware.MustRole(c))
		if order != nil {
			go h.notifUC.NotifyUser(context.Background(), order.CustomerID,
				"Водитель найден! 🚛",
				"Водитель принял вашу заявку и скоро выедет",
				map[string]string{"order_id": id.String(), "type": "order_accepted"})
		}
	}
	h.suggestReturn(id, driverID, "accepted")
	dto.OK(c, gin.H{"message": "order accepted"})
}

// ToPickup — водитель выехал за грузом.
func (h *OrderHandler) ToPickup(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		dto.BadRequest(c, "invalid order id")
		return
	}
	driverID := middleware.MustUserID(c)
	if err := h.uc.DepartToPickup(c.Request.Context(), id, driverID); err != nil {
		if domainerrors.Is(err, domainerrors.ErrForbidden) {
			dto.Forbidden(c)
			return
		}
		dto.Fail(c, http.StatusConflict, "cannot change status")
		return
	}
	h.notifyCustomerByOrder(id, "Водитель выехал за грузом 🚚", "Водитель направляется на погрузку", "to_pickup")
	dto.OK(c, gin.H{"message": "departed to pickup"})
}

// Arrived — водитель приехал к месту погрузки.
func (h *OrderHandler) Arrived(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		dto.BadRequest(c, "invalid order id")
		return
	}
	driverID := middleware.MustUserID(c)
	if err := h.uc.ArriveAtPickup(c.Request.Context(), id, driverID); err != nil {
		if domainerrors.Is(err, domainerrors.ErrForbidden) {
			dto.Forbidden(c)
			return
		}
		dto.Fail(c, http.StatusConflict, "cannot change status")
		return
	}
	h.notifyCustomerByOrder(id, "Водитель на погрузке 📦", "Водитель прибыл на место погрузки", "arrived_pickup")
	dto.OK(c, gin.H{"message": "arrived at pickup"})
}

// Loading — водитель ожидает/начал погрузку.
func (h *OrderHandler) Loading(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		dto.BadRequest(c, "invalid order id")
		return
	}
	driverID := middleware.MustUserID(c)
	if err := h.uc.StartLoading(c.Request.Context(), id, driverID); err != nil {
		if domainerrors.Is(err, domainerrors.ErrForbidden) {
			dto.Forbidden(c)
			return
		}
		dto.Fail(c, http.StatusConflict, "cannot change status")
		return
	}
	dto.OK(c, gin.H{"message": "loading"})
}

func (h *OrderHandler) Start(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		dto.BadRequest(c, "invalid order id")
		return
	}
	driverID := middleware.MustUserID(c)
	if err := h.uc.StartDelivery(c.Request.Context(), id, driverID); err != nil {
		if domainerrors.Is(err, domainerrors.ErrForbidden) {
			dto.Forbidden(c)
			return
		}
		dto.Internal(c, err)
		return
	}
	if h.notifUC != nil {
		order, _ := h.uc.GetByID(c.Request.Context(), id, driverID, middleware.MustRole(c))
		if order != nil {
			go h.notifUC.NotifyUser(context.Background(), order.CustomerID,
				"Перевозка началась! 🚚",
				"Водитель выехал с вашим грузом",
				map[string]string{"order_id": id.String(), "type": "delivery_started"})
		}
	}
	dto.OK(c, gin.H{"message": "delivery started"})
}

func (h *OrderHandler) Complete(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		dto.BadRequest(c, "invalid order id")
		return
	}
	if err := h.uc.CompleteDelivery(c.Request.Context(), id, middleware.MustUserID(c)); err != nil {
		if domainerrors.Is(err, domainerrors.ErrForbidden) {
			dto.Forbidden(c)
			return
		}
		dto.Internal(c, err)
		return
	}
	h.notifyCustomerByOrder(id, "Груз доставлен ✅", "Ваш груз успешно доставлен", "completed")
	h.suggestReturn(id, middleware.MustUserID(c), "completed")
	dto.OK(c, gin.H{"message": "delivery completed"})
}

func (h *OrderHandler) StartWaiting(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		dto.BadRequest(c, "invalid order id")
		return
	}
	if err := h.uc.StartWaiting(c.Request.Context(), id, middleware.MustUserID(c)); err != nil {
		dto.Fail(c, http.StatusBadRequest, err.Error())
		return
	}
	dto.OK(c, gin.H{"message": "waiting started"})
}

func (h *OrderHandler) StopWaiting(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		dto.BadRequest(c, "invalid order id")
		return
	}
	res, err := h.uc.StopWaiting(c.Request.Context(), id, middleware.MustUserID(c))
	if err != nil {
		dto.Fail(c, http.StatusBadRequest, err.Error())
		return
	}
	dto.OK(c, res)
}

func mapOrder(o *entity.Order) dto.OrderResponse {
	var scheduledAt *string
	if o.ScheduledAt != nil {
		s := o.ScheduledAt.Format(time.RFC3339)
		scheduledAt = &s
	}
	var assignedDriver *string
	if o.AssignedDriverID != nil {
		s := o.AssignedDriverID.String()
		assignedDriver = &s
	}
	wps := make([]dto.WaypointDTO, 0, len(o.Waypoints))
	for _, w := range o.Waypoints {
		wps = append(wps, dto.WaypointDTO{Country: w.Country, Region: w.Region, Comment: w.Comment})
	}
	if len(wps) == 0 {
		// старые заявки без точек — показываем как 2 точки (откуда/куда)
		wps = append(wps,
			dto.WaypointDTO{Country: o.FromCountry, Region: o.FromRegion},
			dto.WaypointDTO{Country: o.ToCountry, Region: o.ToRegion},
		)
	}
	return dto.OrderResponse{
		ID: o.ID.String(), OrderNumber: o.OrderNumber, CustomerID: o.CustomerID.String(),
		AssignedDriverID: assignedDriver,
		Waypoints:        wps,
		FromCountry:      o.FromCountry, FromRegion: o.FromRegion,
		ToCountry: o.ToCountry, ToRegion: o.ToRegion,
		LoadAddress: o.LoadAddress, UnloadAddress: o.UnloadAddress,
		CargoDesc: o.CargoDescription, WeightKg: o.WeightKg, VolumeM3: o.VolumeM3,
		VehicleType: string(o.VehicleTypeReq), DeliveryType: string(o.DeliveryType),
		ScheduledAt: scheduledAt, Status: string(o.Status),
		TotalCost:           o.TotalCost,
		WaitingMinutes:      o.WaitingMinutes,
		WaitingSurchargeUzs: o.WaitingSurchargeUzs,
		CreatedAt:           o.CreatedAt.Format(time.RFC3339),
	}
}
