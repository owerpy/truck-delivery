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
	"github.com/truck-delivery/platform/pkg/pagination"
)

// CallSource — где храним нажатия "Позвонить".
type CallSource interface {
	SaveOrderCall(ctx context.Context, callerID, orderID uuid.UUID, client string, now time.Time) error
	SaveAdCall(ctx context.Context, callerID, adID uuid.UUID, client string, now time.Time) error
	CallList(ctx context.Context, kind, q string, limit, offset int, now time.Time) ([]entity.AdminCall, int64, entity.AdminCallCounts, error)
}

type CallHandler struct{ src CallSource }

func NewCallHandler(src CallSource) *CallHandler { return &CallHandler{src: src} }

// POST /api/v1/calls — человек нажал "Позвонить". Номер не принимаем: его сервер
// берёт сам из заявки или объявления, чтобы в списке не появилось выдуманное.
func (h *CallHandler) Save(c *gin.Context) {
	var req struct {
		OrderID string `json:"order_id"`
		AdID    string `json:"ad_id"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || (req.OrderID == "") == (req.AdID == "") {
		dto.BadRequest(c, "нужна заявка или объявление")
		return
	}
	id, err := uuid.Parse(req.OrderID + req.AdID)
	if err != nil {
		dto.BadRequest(c, "неверный id")
		return
	}
	client := c.GetHeader("X-Client")
	if client != "app" && client != "tma" {
		client = ""
	}
	save := h.src.SaveOrderCall
	if req.AdID != "" {
		save = h.src.SaveAdCall
	}
	if err := save(c.Request.Context(), middleware.MustUserID(c), id, client, time.Now()); err != nil {
		dto.Internal(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// GET /api/v1/admin/calls?kind=orders|ads&q=&page=1&limit=50
func (h *CallHandler) List(c *gin.Context) {
	var pg pagination.Params
	_ = c.ShouldBindQuery(&pg)
	pg.Normalize()
	kind := c.Query("kind")
	if kind != "orders" && kind != "ads" {
		kind = ""
	}
	list, total, counts, err := h.src.CallList(c.Request.Context(), kind, c.Query("q"), pg.Limit, pg.Offset(), time.Now())
	if err != nil {
		dto.Internal(c, err)
		return
	}
	dto.OK(c, gin.H{"calls": list, "counts": counts, "pagination": pagination.NewResponse(pg.Page, pg.Limit, total)})
}
