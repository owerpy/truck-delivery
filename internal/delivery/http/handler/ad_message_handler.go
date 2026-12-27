package handler

import (
	"context"

	"github.com/gin-gonic/gin"

	"github.com/truck-delivery/platform/internal/delivery/http/dto"
	"github.com/truck-delivery/platform/internal/domain/entity"
)

// AdMessageStore — где лежит сообщение автору объявления.
type AdMessageStore interface {
	AdMessage(ctx context.Context) (*entity.AdMessage, error)
	SetAdMessage(ctx context.Context, m *entity.AdMessage) error
}

// AdMessageHandler — готовое сообщение автору объявления из Telegram.
type AdMessageHandler struct {
	store AdMessageStore
	bot   string
}

func NewAdMessageHandler(store AdMessageStore, botUsername string) *AdMessageHandler {
	return &AdMessageHandler{store: store, bot: botUsername}
}

func (h *AdMessageHandler) current(ctx context.Context) (entity.AdMessage, bool, error) {
	m, err := h.store.AdMessage(ctx)
	if err != nil {
		return entity.AdMessage{}, false, err
	}
	if m == nil {
		return entity.DefaultAdMessage(h.bot), false, nil
	}
	return *m, true, nil
}

// GET /api/v1/ad-message — для мини-аппа и приложения.
func (h *AdMessageHandler) Get(c *gin.Context) {
	m, _, err := h.current(c.Request.Context())
	if err != nil {
		dto.Internal(c, err)
		return
	}
	c.Header("Cache-Control", "no-cache")
	dto.OK(c, m)
}

// GET /api/v1/admin/rules/ad-message — то же и исходный текст, к которому можно вернуться.
func (h *AdMessageHandler) AdminGet(c *gin.Context) {
	m, custom, err := h.current(c.Request.Context())
	if err != nil {
		dto.Internal(c, err)
		return
	}
	dto.OK(c, gin.H{"message": m, "custom": custom, "default": entity.DefaultAdMessage(h.bot)})
}

// PUT /api/v1/admin/rules/ad-message {text_ru, text_uz, link}
func (h *AdMessageHandler) Put(c *gin.Context) {
	var m entity.AdMessage
	if err := c.ShouldBindJSON(&m); err != nil {
		dto.BadRequest(c, "проверьте текст сообщения")
		return
	}
	m, err := m.Normalize()
	if err != nil {
		dto.BadRequest(c, err.Error())
		return
	}
	if err := h.store.SetAdMessage(c.Request.Context(), &m); err != nil {
		dto.Internal(c, err)
		return
	}
	h.AdminGet(c)
}

// DELETE /api/v1/admin/rules/ad-message — вернуть исходное.
func (h *AdMessageHandler) Reset(c *gin.Context) {
	if err := h.store.SetAdMessage(c.Request.Context(), nil); err != nil {
		dto.Internal(c, err)
		return
	}
	h.AdminGet(c)
}
