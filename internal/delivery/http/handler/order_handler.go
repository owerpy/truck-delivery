package handler

import (
	"context"
	"errors"
	"math"
	"net/http"
	"strconv"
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
	"github.com/truck-delivery/platform/pkg/geo"
	"github.com/truck-delivery/platform/pkg/pagination"
)

type OrderHandler struct {
	still       StillKeeper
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
					info.VehicleType = string(vs[0].Type)
					info.CapacityKg = vs[0].CapacityKg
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
		PriceUZS:       req.PriceUZS,
		Negotiable:     req.PriceNegotiable,
	}
	for i, w := range req.Waypoints {
		in.Waypoints = append(in.Waypoints, entity.OrderWaypoint{
			Seq: i, Country: w.Country, Region: w.Region, Comment: w.Comment,
		})
	}
	order, err := h.uc.Create(c.Request.Context(), in)
	if errors.Is(err, orderUC.ErrBadPrice) {
		dto.BadRequest(c, err.Error())
		return
	}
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
	var driverUserID, customerID uuid.UUID
	if pre, _ := h.uc.GetByID(context.Background(), id, uuid.Nil, entity.RoleAdmin); pre != nil {
		customerID = pre.CustomerID
		if pre.AssignedDriverID != nil {
			if prof, derr := h.driverRepo.GetByID(context.Background(), *pre.AssignedDriverID); derr == nil && prof != nil {
				driverUserID = prof.UserID
			}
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
	// Отменил сотрудник сервиса — сообщаем обоим: иначе заявка просто исчезает.
	if (role == entity.RoleAdmin || role == entity.RoleDispatcher) && h.notifUC != nil {
		data := map[string]string{"order_id": id.String(), "type": "order_cancelled"}
		if customerID != uuid.Nil {
			go h.notifUC.NotifyUser(context.Background(), customerID,
				"Заявка отменена", "Заявку отменила служба поддержки. Если это ошибка, напишите нам в поддержку.", data)
		}
		if driverUserID != uuid.Nil {
			go h.notifUC.NotifyUser(context.Background(), driverUserID,
				"Заявка отменена ❌", "Заявку отменила служба поддержки.", data)
		}
	}
	dto.NoContent(c)
}

func (h *OrderHandler) Accept(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		dto.BadRequest(c, "invalid order id")
		return
	}
	// Тело необязательно: старые версии приложения шлют пустой PATCH.
	var req struct {
		OfferPrice *float64 `json:"offer_price"`
	}
	if c.Request.ContentLength > 0 {
		_ = c.ShouldBindJSON(&req)
	}
	driverID := middleware.MustUserID(c)
	order, err := h.uc.ReserveOrder(c.Request.Context(), id, driverID, req.OfferPrice)
	if err != nil {
		switch {
		case domainerrors.Is(err, domainerrors.ErrDriverNotAvail):
			dto.Fail(c, http.StatusConflict, "Эта заявка в другую сторону от вашего текущего рейса")
		case domainerrors.Is(err, domainerrors.ErrInvalidTransition):
			dto.Fail(c, http.StatusConflict, "Заявку уже взял другой водитель")
		case errors.Is(err, orderUC.ErrVehicleMismatch):
			dto.Fail(c, http.StatusConflict, "Ваша машина не подходит под эту заявку: не хватает грузоподъёмности или нужен другой кузов")
		case errors.Is(err, orderUC.ErrDeclinedBefore):
			dto.Fail(c, http.StatusConflict, "Заказчик уже выбрал другого водителя для этой заявки")
		case errors.Is(err, orderUC.ErrBadOffer):
			dto.BadRequest(c, "Неверная цена")
		default:
			dto.Internal(c, err)
		}
		return
	}
	go h.notifyReservation(id, driverID)
	h.suggestReturn(id, driverID, "accepted")
	c.JSON(http.StatusOK, gin.H{"success": true, "data": gin.H{
		"message": "order reserved", "confirm_state": order.ConfirmState,
		"offered_price": order.OfferedPrice, "reserved_until": reservedUntil(order),
	}})
}

var tashkent = func() *time.Location {
	if l, err := time.LoadLocation("Asia/Tashkent"); err == nil {
		return l
	}
	return time.FixedZone("UZT", 5*3600)
}()

func fmtSum(v float64) string {
	s := strconv.FormatInt(int64(v+0.5), 10)
	out := make([]byte, 0, len(s)+len(s)/3)
	for i := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			out = append(out, ' ')
		}
		out = append(out, s[i])
	}
	return string(out)
}

// notifyReservation — заказчику: «водитель хочет взять заявку», с машиной и ценой.
func (h *OrderHandler) notifyReservation(orderID, driverUserID uuid.UUID) {
	if h.notifUC == nil {
		return
	}
	ctx := context.Background()
	o, err := h.uc.GetByID(ctx, orderID, uuid.Nil, entity.RoleAdmin)
	if err != nil || o == nil || !o.Pending() {
		return
	}
	who := "Водитель"
	if h.userRepo != nil {
		if u, err := h.userRepo.GetByID(ctx, driverUserID); err == nil && u.FullName != "" {
			who = u.FullName
		}
	}
	if o.AssignedDriverID != nil && h.vehicleRepo != nil {
		if vs, err := h.vehicleRepo.GetByDriverID(ctx, *o.AssignedDriverID); err == nil && len(vs) > 0 && vs[0].Model != "" {
			who += ", " + vs[0].Model
		}
	}
	until := ""
	if o.ReservedUntil != nil {
		until = o.ReservedUntil.In(tashkent).Format("15:04")
	}
	title := "Водитель хочет взять заявку"
	body := who + ". Подтвердите до " + until + " — иначе подтвердится сама."
	if o.OfferedPrice != nil {
		title = "Водитель предлагает свою цену"
		body = who + " — " + fmtSum(*o.OfferedPrice) + " сум"
		if o.TotalCost != nil {
			body += " вместо " + fmtSum(*o.TotalCost)
		}
		body += ". Ответьте до " + until + "."
	}
	h.notifUC.NotifyUser(ctx, o.CustomerID, title, body,
		map[string]string{"order_id": orderID.String(), "type": "reservation", "open": "order:" + orderID.String()})
}

func (h *OrderHandler) notifyDriverProfile(drv *entity.DriverProfile, orderID uuid.UUID, title, body, typ, open string) {
	if h.notifUC == nil || drv == nil {
		return
	}
	data := map[string]string{"order_id": orderID.String(), "type": typ}
	if open != "" {
		data["open"] = open
	}
	go h.notifUC.NotifyUser(context.Background(), drv.UserID, title, body, data)
}

func (h *OrderHandler) reservationErr(c *gin.Context, err error) {
	switch {
	case domainerrors.Is(err, domainerrors.ErrNotFound):
		dto.NotFound(c)
	case domainerrors.Is(err, domainerrors.ErrForbidden):
		dto.Forbidden(c)
	case errors.Is(err, orderUC.ErrNotPending):
		dto.Fail(c, http.StatusConflict, "Бронь уже не ждёт ответа")
	default:
		dto.Internal(c, err)
	}
}

// ConfirmDriver — PATCH /orders/:id/confirm-driver: заказчик согласен.
func (h *OrderHandler) ConfirmDriver(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		dto.BadRequest(c, "invalid order id")
		return
	}
	o, drv, err := h.uc.ConfirmDriver(c.Request.Context(), id, middleware.MustUserID(c), middleware.MustRole(c))
	if err != nil {
		h.reservationErr(c, err)
		return
	}
	body := "Можно выезжать за грузом."
	if o.TotalCost != nil {
		body = "Цена " + fmtSum(*o.TotalCost) + " сум. Можно выезжать за грузом."
	}
	h.notifyDriverProfile(drv, id, "✅ Заказчик подтвердил", body, "reservation_confirmed", "order:"+id.String())
	dto.OK(c, h.enrichOrder(c, o))
}

// DeclineDriver — PATCH /orders/:id/decline-driver: заказчик просит другого.
func (h *OrderHandler) DeclineDriver(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		dto.BadRequest(c, "invalid order id")
		return
	}
	o, drv, err := h.uc.DeclineDriver(c.Request.Context(), id, middleware.MustUserID(c), middleware.MustRole(c))
	if err != nil {
		h.reservationErr(c, err)
		return
	}
	h.notifyDriverProfile(drv, id, "Заказчик выбрал другого водителя",
		"Эта заявка больше не ваша. Посмотрите другие грузы.", "reservation_declined", "home")
	dto.OK(c, h.enrichOrder(c, o))
}

// ReleaseReservation — PATCH /orders/:id/release: водитель сам снял бронь.
func (h *OrderHandler) ReleaseReservation(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		dto.BadRequest(c, "invalid order id")
		return
	}
	o, err := h.uc.ReleaseByDriver(c.Request.Context(), id, middleware.MustUserID(c))
	if err != nil {
		h.reservationErr(c, err)
		return
	}
	if h.notifUC != nil {
		go h.notifUC.NotifyUser(context.Background(), o.CustomerID, "Водитель отказался от заявки",
			"Ищем другого водителя — заявка снова в поиске.",
			map[string]string{"order_id": id.String(), "type": "reservation_released", "open": "order:" + id.String()})
	}
	dto.OK(c, gin.H{"message": "released"})
}

// stageErr — общий ответ на ошибку этапа рейса.
func stageErr(c *gin.Context, err error) {
	switch {
	case domainerrors.Is(err, domainerrors.ErrForbidden):
		dto.Forbidden(c)
	case errors.Is(err, entity.ErrAwaitingConfirm):
		dto.Fail(c, http.StatusConflict, "Ждём подтверждения заказчика, обычно до 15 минут")
	default:
		dto.Fail(c, http.StatusConflict, "cannot change status")
	}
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
		stageErr(c, err)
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
		stageErr(c, err)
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
		stageErr(c, err)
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
		stageErr(c, err)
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
		stageErr(c, err)
		return
	}
	h.notifyCustomerByOrder(id, "Груз доставлен ✅", "Ваш груз успешно доставлен", "completed")
	h.suggestReturn(id, middleware.MustUserID(c), "completed")
	dto.OK(c, gin.H{"message": "delivery completed"})
}

// StillKeeper — заказчик подтверждает, что заявка ещё нужна.
type StillKeeper interface {
	Keep(ctx context.Context, id, customerID uuid.UUID) error
}

func (h *OrderHandler) SetStillKeeper(k StillKeeper) { h.still = k }

// PATCH /api/v1/orders/:id/still — "да, заявка ещё нужна".
func (h *OrderHandler) Still(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil || h.still == nil {
		dto.BadRequest(c, "invalid order id")
		return
	}
	if err := h.still.Keep(c.Request.Context(), id, middleware.MustUserID(c)); err != nil {
		stageErr(c, err)
		return
	}
	dto.OK(c, gin.H{"ask_still": false})
}

// PATCH /api/v1/admin/orders/:id/complete — груз довезли, а водитель не отметил.
func (h *OrderHandler) AdminComplete(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		dto.BadRequest(c, "invalid order id")
		return
	}
	o, err := h.uc.GetByID(c.Request.Context(), id, uuid.Nil, entity.RoleAdmin)
	if err == nil {
		err = h.uc.CompleteByStaff(c.Request.Context(), id)
	}
	if err != nil {
		stageErr(c, err)
		return
	}
	h.notifyCustomerByOrder(id, "Груз доставлен ✅", "Рейс завершила служба поддержки. Если груз не пришёл, напишите нам в поддержку.", "completed")
	if o.AssignedDriverID != nil && h.notifUC != nil {
		if prof, derr := h.driverRepo.GetByID(c.Request.Context(), *o.AssignedDriverID); derr == nil && prof != nil {
			go h.notifUC.NotifyUser(context.Background(), prof.UserID, "Рейс завершён",
				"Рейс "+o.FromRegion+" – "+o.ToRegion+" завершила служба поддержки. Можно брать новые заявки.",
				map[string]string{"order_id": id.String(), "type": "completed"})
		}
	}
	dto.OK(c, gin.H{"message": "completed"})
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
		DistanceKm:       orderKm(o),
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
		ConfirmState:        confirmState(o),
		OfferedPrice:        o.OfferedPrice,
		ReservedUntil:       reservedUntil(o),
		AskStill:            o.AskStill,
	}
}

func confirmState(o *entity.Order) string {
	if o.ConfirmState == "" {
		return entity.ConfirmConfirmed
	}
	return o.ConfirmState
}

func reservedUntil(o *entity.Order) *string {
	if o.ReservedUntil == nil {
		return nil
	}
	s := o.ReservedUntil.UTC().Format(time.RFC3339)
	return &s
}

// orderKm — расстояние заявки по дорогам через все точки; 0, если какой-то области нет в справочнике.
func orderKm(o *entity.Order) float64 {
	regions := []string{o.FromRegion, o.ToRegion}
	if len(o.Waypoints) >= 2 {
		regions = regions[:0]
		for _, w := range o.Waypoints {
			regions = append(regions, w.Region)
		}
	}
	for _, r := range regions {
		if !geo.KnownRegion(r) {
			return 0
		}
	}
	return math.Round(geo.RouteKm(regions))
}
