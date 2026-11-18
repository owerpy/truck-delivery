package handler

import (
	"context"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/truck-delivery/platform/internal/delivery/http/dto"
	"github.com/truck-delivery/platform/internal/domain/entity"
)

// AnalyticsSource — продуктовые метрики (postgres.AnalyticsRepo).
type AnalyticsSource interface {
	Analytics(ctx context.Context, days int, now time.Time) (*entity.Analytics, error)
}

type AnalyticsHandler struct{ src AnalyticsSource }

func NewAnalyticsHandler(src AnalyticsSource) *AnalyticsHandler { return &AnalyticsHandler{src: src} }

// GET /admin/analytics?days=30 — DAU/WAU/MAU, заявки в день, время до отклика,
// воронки регистрации водителя и заказчика.
func (h *AnalyticsHandler) Get(c *gin.Context) {
	days, _ := strconv.Atoi(c.DefaultQuery("days", "30"))
	a, err := h.src.Analytics(c.Request.Context(), days, time.Now())
	if err != nil {
		dto.Internal(c, err)
		return
	}
	dto.OK(c, a)
}
