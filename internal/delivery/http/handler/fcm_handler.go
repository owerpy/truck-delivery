package handler

import (
	"github.com/gin-gonic/gin"
	"github.com/truck-delivery/platform/internal/delivery/http/dto"
	"github.com/truck-delivery/platform/internal/delivery/http/middleware"
	"github.com/truck-delivery/platform/internal/domain/repository"
	"github.com/truck-delivery/platform/pkg/fcm"
)

type FCMHandler struct {
	userRepo repository.UserRepository
	fcm      *fcm.Sender
}

func NewFCMHandler(userRepo repository.UserRepository, fcmSender *fcm.Sender) *FCMHandler {
	return &FCMHandler{userRepo: userRepo, fcm: fcmSender}
}

func (h *FCMHandler) SaveToken(c *gin.Context) {
	var req struct {
		FCMToken string `json:"fcm_token" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		dto.BadRequest(c, err.Error())
		return
	}
	userID := middleware.MustUserID(c)
	user, err := h.userRepo.GetByID(c.Request.Context(), userID)
	if err != nil {
		dto.NotFound(c)
		return
	}
	user.FCMToken = req.FCMToken
	if err := h.userRepo.Update(c.Request.Context(), user); err != nil {
		dto.Internal(c, err)
		return
	}
	dto.OK(c, gin.H{"message": "fcm token saved"})
}

// DELETE /me/fcm-token — человек выключил уведомления в приложении: пуши больше не шлём
// (в Telegram и в ленту под колокольчиком они по-прежнему попадают).
func (h *FCMHandler) DeleteToken(c *gin.Context) {
	userID := middleware.MustUserID(c)
	user, err := h.userRepo.GetByID(c.Request.Context(), userID)
	if err != nil {
		dto.NotFound(c)
		return
	}
	user.FCMToken = ""
	if err := h.userRepo.Update(c.Request.Context(), user); err != nil {
		dto.Internal(c, err)
		return
	}
	dto.NoContent(c)
}
