package handler

import (
	"context"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/truck-delivery/platform/internal/delivery/http/dto"
	"github.com/truck-delivery/platform/internal/delivery/http/middleware"
	"github.com/truck-delivery/platform/internal/repository/postgres"
)

// NotificationFeed — лента уведомлений (postgres.NotificationRepo).
type NotificationFeed interface {
	List(ctx context.Context, userID uuid.UUID, limit int) ([]postgres.Notification, int, error)
	Unread(ctx context.Context, userID uuid.UUID) (int, error)
	MarkRead(ctx context.Context, userID uuid.UUID, id *uuid.UUID) error
}

type NotificationHandler struct{ feed NotificationFeed }

func NewNotificationHandler(f NotificationFeed) *NotificationHandler {
	return &NotificationHandler{feed: f}
}

// GET /me/notifications?limit=50 — последние уведомления и сколько непрочитанных.
func (h *NotificationHandler) List(c *gin.Context) {
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "50"))
	items, unread, err := h.feed.List(c.Request.Context(), middleware.MustUserID(c), limit)
	if err != nil {
		dto.Internal(c, err)
		return
	}
	dto.OK(c, gin.H{"items": items, "unread": unread})
}

// GET /me/notifications/unread — только счётчик для колокольчика.
func (h *NotificationHandler) Unread(c *gin.Context) {
	n, err := h.feed.Unread(c.Request.Context(), middleware.MustUserID(c))
	if err != nil {
		dto.Internal(c, err)
		return
	}
	dto.OK(c, gin.H{"unread": n})
}

// POST /me/notifications/read {id?} — без id отмечает прочитанными все.
func (h *NotificationHandler) Read(c *gin.Context) {
	var req struct {
		ID string `json:"id"`
	}
	_ = c.ShouldBindJSON(&req)
	var id *uuid.UUID
	if req.ID != "" {
		u, err := uuid.Parse(req.ID)
		if err != nil {
			dto.BadRequest(c, "неверный id")
			return
		}
		id = &u
	}
	if err := h.feed.MarkRead(c.Request.Context(), middleware.MustUserID(c), id); err != nil {
		dto.Internal(c, err)
		return
	}
	dto.NoContent(c)
}
