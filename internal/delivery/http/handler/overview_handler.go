package handler

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/truck-delivery/platform/internal/delivery/http/dto"
	"github.com/truck-delivery/platform/internal/domain/entity"
	"github.com/truck-delivery/platform/pkg/pagination"
)

// OverviewSource — сводка для первого экрана панели и заявки с людьми.
type OverviewSource interface {
	PanelSource
	Overview(ctx context.Context, days int, now time.Time) (*entity.Overview, error)
	AdminOrders(ctx context.Context, statuses, q string, limit, offset int) ([]entity.AdminOrder, int64, error)
	SearchUsers(ctx context.Context, q string, limit int) ([]entity.AdminSearchUser, error)
	Goals(ctx context.Context, now time.Time) (*entity.OverviewGoals, error)
	SetGoals(ctx context.Context, orders, trips, drivers int64) error
}

type OverviewHandler struct{ src OverviewSource }

func NewOverviewHandler(src OverviewSource) *OverviewHandler { return &OverviewHandler{src: src} }

// GET /api/v1/admin/overview?days=30
func (h *OverviewHandler) Get(c *gin.Context) {
	days, _ := strconv.Atoi(c.DefaultQuery("days", "30"))
	o, err := h.src.Overview(c.Request.Context(), days, time.Now())
	if err != nil {
		dto.Internal(c, err)
		return
	}
	dto.OK(c, o)
}

// GET /api/v1/admin/orders?status=searching,created&q=ташкент&page=1&limit=100
func (h *OverviewHandler) Orders(c *gin.Context) {
	var pg pagination.Params
	_ = c.ShouldBindQuery(&pg)
	pg.Normalize()
	orders, total, err := h.src.AdminOrders(c.Request.Context(), c.Query("status"), c.Query("q"), pg.Limit, pg.Offset())
	if err != nil {
		dto.Internal(c, err)
		return
	}
	dto.OK(c, gin.H{
		"orders":     orders,
		"pagination": pagination.NewResponse(pg.Page, pg.Limit, total),
	})
}

// GET /api/v1/admin/search?q=... — общий поиск: заявки и люди.
func (h *OverviewHandler) Search(c *gin.Context) {
	q := strings.TrimSpace(c.Query("q"))
	if len([]rune(q)) < 2 {
		dto.OK(c, gin.H{"orders": []entity.AdminOrder{}, "users": []entity.AdminSearchUser{}})
		return
	}
	orders, _, err := h.src.AdminOrders(c.Request.Context(), "", q, 5, 0)
	if err != nil {
		dto.Internal(c, err)
		return
	}
	users, err := h.src.SearchUsers(c.Request.Context(), q, 6)
	if err != nil {
		dto.Internal(c, err)
		return
	}
	dto.OK(c, gin.H{"orders": orders, "users": users})
}

type goalsRequest struct {
	Orders  int64 `json:"orders"`
	Trips   int64 `json:"trips"`
	Drivers int64 `json:"drivers"`
}

// PUT /api/v1/admin/goals — цели на месяц. Нули снимают цель.
func (h *OverviewHandler) PutGoals(c *gin.Context) {
	var req goalsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		dto.BadRequest(c, "нужны числа: orders, trips, drivers")
		return
	}
	const max = 1_000_000
	if req.Orders < 0 || req.Trips < 0 || req.Drivers < 0 || req.Orders > max || req.Trips > max || req.Drivers > max {
		dto.BadRequest(c, "цель должна быть от 0 до 1 000 000")
		return
	}
	if err := h.src.SetGoals(c.Request.Context(), req.Orders, req.Trips, req.Drivers); err != nil {
		dto.Internal(c, err)
		return
	}
	g, err := h.src.Goals(c.Request.Context(), time.Now())
	if err != nil {
		dto.Internal(c, err)
		return
	}
	dto.OK(c, g)
}
