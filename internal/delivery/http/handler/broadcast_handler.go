package handler

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/truck-delivery/platform/internal/delivery/http/dto"
	"github.com/truck-delivery/platform/internal/delivery/http/middleware"
	"github.com/truck-delivery/platform/internal/domain/entity"
	"github.com/truck-delivery/platform/internal/usecase/broadcast"
)

// BroadcastStore – рассылки водителям.
type BroadcastStore interface {
	Audience(ctx context.Context) (push, tg int, err error)
	Loads(ctx context.Context) (int, []string, error)
	List(ctx context.Context) ([]entity.Broadcast, error)
	Schedule(ctx context.Context, uz, ru string, at time.Time, by uuid.UUID) (bool, error)
	Cancel(ctx context.Context, id uuid.UUID) (bool, error)
}

type BroadcastHandler struct {
	store BroadcastStore
	now   func() time.Time
}

func NewBroadcastHandler(s BroadcastStore) *BroadcastHandler {
	return &BroadcastHandler{store: s, now: time.Now}
}

// nextMorning – ближайшие 10:00 по Ташкенту.
func nextMorning(now time.Time) time.Time {
	t := now.In(broadcast.Tashkent)
	at := time.Date(t.Year(), t.Month(), t.Day(), 10, 0, 0, 0, broadcast.Tashkent)
	if !at.After(t) {
		at = at.AddDate(0, 0, 1)
	}
	return at
}

// GET /api/v1/admin/broadcasts – кому уйдёт, как будет выглядеть и что уже отправляли.
func (h *BroadcastHandler) List(c *gin.Context) {
	ctx := c.Request.Context()
	push, tg, err := h.store.Audience(ctx)
	if err != nil {
		dto.Internal(c, err)
		return
	}
	n, regions, err := h.store.Loads(ctx)
	if err != nil {
		dto.Internal(c, err)
		return
	}
	list, err := h.store.List(ctx)
	if err != nil {
		dto.Internal(c, err)
		return
	}
	now := h.now()
	dto.OK(c, gin.H{
		"push": push, "telegram": tg, "loads": n, "title": broadcast.Title(n),
		"cities_uz": broadcast.Fill("{города}", "uz", regions), "cities_ru": broadcast.Fill("{города}", "ru", regions),
		"default_uz": broadcast.DefaultUz, "default_ru": broadcast.DefaultRu,
		"next_morning": nextMorning(now), "can_now": broadcast.OpenHours(now), "list": list,
	})
}

// POST /api/v1/admin/broadcasts {text_uz, text_ru, when: now|morning}
func (h *BroadcastHandler) Create(c *gin.Context) {
	var req struct {
		TextUz string `json:"text_uz"`
		TextRu string `json:"text_ru"`
		When   string `json:"when"`
	}
	if c.ShouldBindJSON(&req) != nil {
		dto.BadRequest(c, "проверьте текст")
		return
	}
	uz, ru := strings.TrimSpace(req.TextUz), strings.TrimSpace(req.TextRu)
	if uz == "" || ru == "" {
		dto.BadRequest(c, "Нужен текст на обоих языках.")
		return
	}
	if len([]rune(uz)) > broadcast.MaxText || len([]rune(ru)) > broadcast.MaxText {
		dto.BadRequest(c, "Текст слишком длинный: до 300 знаков на каждом языке.")
		return
	}
	now := h.now()
	at := nextMorning(now)
	if req.When == "now" {
		if !broadcast.OpenHours(now) {
			c.JSON(http.StatusConflict, gin.H{"error": "Сейчас поздно: водителям пишем с 9 до 20."})
			return
		}
		at = now
	} else if req.When != "morning" {
		dto.BadRequest(c, "когда отправить: now или morning")
		return
	}
	ok, err := h.store.Schedule(c.Request.Context(), uz, ru, at, middleware.MustUserID(c))
	if err != nil {
		dto.Internal(c, err)
		return
	}
	if !ok {
		c.JSON(http.StatusConflict, gin.H{"error": "Одна рассылка уже ждёт отправки."})
		return
	}
	dto.OK(c, gin.H{"send_at": at})
}

// DELETE /api/v1/admin/broadcasts/:id – отменить, пока не началась.
func (h *BroadcastHandler) Cancel(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		dto.BadRequest(c, "invalid id")
		return
	}
	ok, err := h.store.Cancel(c.Request.Context(), id)
	if err != nil {
		dto.Internal(c, err)
		return
	}
	if !ok {
		c.JSON(http.StatusConflict, gin.H{"error": "Рассылка уже началась или закончилась."})
		return
	}
	dto.OK(c, gin.H{"cancelled": true})
}
