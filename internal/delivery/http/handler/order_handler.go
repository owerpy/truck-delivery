package handler

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/truck-delivery/platform/internal/delivery/http/dto"
	"github.com/truck-delivery/platform/internal/delivery/http/middleware"
	domainerrors "github.com/truck-delivery/platform/internal/domain/errors"
	"github.com/truck-delivery/platform/internal/domain/entity"
	"github.com/truck-delivery/platform/internal/domain/repository"
	orderUC "github.com/truck-delivery/platform/internal/usecase/order"
	assignmentUC "github.com/truck-delivery/platform/internal/usecase/assignment"
	notifUC "github.com/truck-delivery/platform/internal/usecase/notification"
	"github.com/truck-delivery/platform/pkg/pagination"
)

type OrderHandler struct {
	uc         orderUC.UseCase
	assignUC   assignmentUC.UseCase
	driverRepo repository.DriverRepository
	notifUC    *notifUC.UseCase
}

func NewOrderHandler(uc orderUC.UseCase, assignUC assignmentUC.UseCase) *OrderHandler {
	return &OrderHandler{uc: uc, assignUC: assignUC}
}

func NewOrderHandlerWithDriver(uc orderUC.UseCase, assignUC assignmentUC.UseCase, dr repository.DriverRepository, notif *notifUC.UseCase) *OrderHandler {
	return &OrderHandler{uc: uc, assignUC: assignUC, driverRepo: dr, notifUC: notif}
}

// CreateOrder godoc
// @Summary      Создать заявку на перевозку
// @Description  Создаёт новую заявку и запускает поиск водителя
// @Tags         Orders
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        body body dto.CreateOrderRequest true "Параметры заявки"
// @Success      201  {object}  map[string]dto.OrderResponse
// @Failure      400  {object}  dto.ErrorResponse
// @Failure      401  {object}  dto.ErrorResponse
// @Failure      403  {object}  dto.ErrorResponse "Только для роли customer"
// @Router       /api/v1/orders [post]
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
	in := orderUC.CreateInput{
		CustomerID:     customerID,
		LoadAddress:    req.LoadAddress,
		UnloadAddress:  req.UnloadAddress,
		CargoDesc:      req.CargoDesc,
		WeightKg:       req.WeightKg,
		VolumeM3:       req.VolumeM3,
		VehicleTypeReq: entity.VehicleType(req.VehicleTypeReq),
		DeliveryType:   entity.DeliveryType(req.DeliveryType),
	}
	_ = scheduledAt
	order, err := h.uc.Create(c.Request.Context(), in)
	if err != nil {
		dto.Internal(c, err)
		return
	}
	go func() { _ = h.assignUC.StartSearch(context.Background(), order.ID) }()
	c.JSON(http.StatusCreated, gin.H{"data": mapOrder(order)})
}

// ListOrders godoc
// @Summary      Список заявок
// @Description  Возвращает заявки текущего пользователя (customer видит только свои)
// @Tags         Orders
// @Produce      json
// @Security     BearerAuth
// @Param        page  query  int  false  "Страница"   default(1)
// @Param        limit query  int  false  "Лимит"      default(20)
// @Success      200  {object}  map[string]interface{}
// @Failure      401  {object}  dto.ErrorResponse
// @Router       /api/v1/orders [get]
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
		// Тип запроса через query param: available=true -> searching заявки
		//                                my=true -> заявки этого водителя
		qType := c.DefaultQuery("type", "available")
		if qType == "my" {
			// Заявки принятые этим водителем
			if h.driverRepo != nil {
				profile, err := h.driverRepo.GetByUserID(c.Request.Context(), requesterID)
				if err == nil {
					filter.DriverID = &profile.ID
				}
			}
		} else {
			// Доступные заявки для всех водителей
			searching := entity.OrderStatusSearching
			filter.Status = &searching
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

// GetOrder godoc
// @Summary      Получить заявку по ID
// @Tags         Orders
// @Produce      json
// @Security     BearerAuth
// @Param        id  path  string  true  "UUID заявки"
// @Success      200  {object}  map[string]dto.OrderResponse
// @Failure      403  {object}  dto.ErrorResponse
// @Failure      404  {object}  dto.ErrorResponse
// @Router       /api/v1/orders/{id} [get]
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
		if domainerrors.Is(err, domainerrors.ErrNotFound) { dto.NotFound(c); return }
		if domainerrors.Is(err, domainerrors.ErrForbidden) { dto.Forbidden(c); return }
		dto.Internal(c, err)
		return
	}
	dto.OK(c, mapOrder(order))
}

// CancelOrder godoc
// @Summary      Отменить заявку
// @Tags         Orders
// @Produce      json
// @Security     BearerAuth
// @Param        id  path  string  true  "UUID заявки"
// @Success      204  "Заявка отменена"
// @Failure      403  {object}  dto.ErrorResponse
// @Failure      404  {object}  dto.ErrorResponse
// @Router       /api/v1/orders/{id}/cancel [patch]
func (h *OrderHandler) Cancel(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil { dto.BadRequest(c, "invalid order id"); return }
	if err := h.uc.Cancel(c.Request.Context(), id, middleware.MustUserID(c), middleware.MustRole(c)); err != nil {
		if domainerrors.Is(err, domainerrors.ErrForbidden) { dto.Forbidden(c); return }
		dto.Internal(c, err)
		return
	}
	dto.NoContent(c)
}

// AcceptOrder godoc
// @Summary      Принять заявку (водитель)
// @Tags         Orders
// @Produce      json
// @Security     BearerAuth
// @Param        id path string true "UUID заявки"
// @Success      200  {object}  map[string]interface{}
// @Failure      403  {object}  dto.ErrorResponse
// @Router       /api/v1/orders/{id}/accept [patch]
func (h *OrderHandler) Accept(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil { dto.BadRequest(c, "invalid order id"); return }
	driverID := middleware.MustUserID(c)
	if err := h.uc.AcceptOrder(c.Request.Context(), id, driverID); err != nil {
		dto.Internal(c, err)
		return
	}
	// Уведомляем заказчика
	if h.notifUC != nil {
		order, _ := h.uc.GetByID(c.Request.Context(), id, middleware.MustUserID(c), h.getRole(c))
		if order != nil {
			go h.notifUC.NotifyUser(c.Request.Context(), order.CustomerID,
				"Водитель найден! 🚛",
				"Водитель принял вашу заявку и скоро выедет",
				map[string]string{"order_id": id.String(), "type": "order_accepted"})
		}
	}
	dto.OK(c, gin.H{"message": "order accepted"})
}

// StartDelivery godoc
// @Summary      Начать перевозку (водитель)
// @Tags         Orders
// @Produce      json
// @Security     BearerAuth
// @Param        id  path  string  true  "UUID заявки"
// @Success      200  {object}  map[string]interface{}
// @Failure      403  {object}  dto.ErrorResponse
// @Router       /api/v1/orders/{id}/start [patch]
func (h *OrderHandler) Start(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil { dto.BadRequest(c, "invalid order id"); return }
	if err := h.uc.StartDelivery(c.Request.Context(), id, middleware.MustUserID(c)); err != nil {
		if domainerrors.Is(err, domainerrors.ErrForbidden) { dto.Forbidden(c); return }
		dto.Internal(c, err)
		return
	}
	if h.notifUC != nil {
		order, _ := h.uc.GetByID(c.Request.Context(), id, middleware.MustUserID(c), h.getRole(c))
		if order != nil {
			go h.notifUC.NotifyUser(c.Request.Context(), order.CustomerID,
				"Перевозка началась! 🚚",
				"Водитель выехал с вашим грузом",
				map[string]string{"order_id": id.String(), "type": "delivery_started"})
		}
	}
	dto.OK(c, gin.H{"message": "delivery started"})
}

// CompleteDelivery godoc
// @Summary      Завершить перевозку (водитель)
// @Tags         Orders
// @Produce      json
// @Security     BearerAuth
// @Param        id  path  string  true  "UUID заявки"
// @Success      200  {object}  map[string]interface{}
// @Failure      403  {object}  dto.ErrorResponse
// @Router       /api/v1/orders/{id}/complete [patch]
func (h *OrderHandler) Complete(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil { dto.BadRequest(c, "invalid order id"); return }
	if err := h.uc.CompleteDelivery(c.Request.Context(), id, middleware.MustUserID(c)); err != nil {
		if domainerrors.Is(err, domainerrors.ErrForbidden) { dto.Forbidden(c); return }
		dto.Internal(c, err)
		return
	}
	dto.OK(c, gin.H{"message": "delivery completed"})
}

func mapOrder(o *entity.Order) dto.OrderResponse {
	var scheduledAt *string
	if o.ScheduledAt != nil {
		s := o.ScheduledAt.Format(time.RFC3339)
		scheduledAt = &s
	}
	return dto.OrderResponse{
		ID: o.ID.String(), CustomerID: o.CustomerID.String(),
		LoadAddress: o.LoadAddress, UnloadAddress: o.UnloadAddress,
		CargoDesc: o.CargoDescription, WeightKg: o.WeightKg, VolumeM3: o.VolumeM3,
		VehicleType: string(o.VehicleTypeReq), DeliveryType: string(o.DeliveryType),
		ScheduledAt: scheduledAt, Status: string(o.Status),
<<<<<<< HEAD
		CreatedAt: o.CreatedAt.Format(time.RFC3339),
=======
		TotalCost: o.TotalCost, CreatedAt: o.CreatedAt.Format(time.RFC3339),
>>>>>>> d63406f9289b56fc77dbdd6f90c642f1693b1f4c
	}
}

func (h *OrderHandler) getRole(c *gin.Context) entity.Role {
	return middleware.MustRole(c)
<<<<<<< HEAD
}
=======
}
>>>>>>> d63406f9289b56fc77dbdd6f90c642f1693b1f4c
