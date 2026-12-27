package handler

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"go.uber.org/zap"

	"github.com/truck-delivery/platform/internal/delivery/http/dto"
	"github.com/truck-delivery/platform/internal/delivery/http/middleware"
	"github.com/truck-delivery/platform/internal/domain/entity"
	"github.com/truck-delivery/platform/pkg/adminauth"
	"github.com/truck-delivery/platform/pkg/logger"
	"github.com/truck-delivery/platform/pkg/tgauth"
)

// TelegramStaffSource — кому из аккаунтов Telegram бот открывает панель.
type TelegramStaffSource interface {
	StaffByTelegram(ctx context.Context, telegramID int64) (*adminauth.TelegramStaff, error)
	StaffTelegramLogin(ctx context.Context, telegramID int64, passMark string) error
	StaffSetPassword(ctx context.Context, userID uuid.UUID, passHash string) error
}

// SetTelegramStaff включает вход в панель из Telegram.
func (h *AuthHandler) SetTelegramStaff(src TelegramStaffSource) *AuthHandler {
	h.tgStaff = src
	return h
}

// panelInitAge — сколько живут данные открытия. Панель входит сразу при запуске,
// поэтому долгий срок, как у мини-аппа, здесь не нужен.
const panelInitAge = time.Hour

// POST /api/v1/auth/telegram/admin {init_data, password?} — вход в панель из бота.
//
// Подпись Telegram заменяет код из SMS: она доказывает, что открыл именно этот
// аккаунт. Пароль остаётся: спрашиваем при первом входе и после его смены.
func (h *AuthHandler) TelegramAdmin(c *gin.Context) {
	var req struct {
		InitData string `json:"init_data" binding:"required"`
		Password string `json:"password"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		dto.BadRequest(c, "init_data is required")
		return
	}
	who, err := tgauth.ValidateUser(req.InitData, h.tgBotToken, panelInitAge)
	if err != nil {
		if strings.Contains(err.Error(), "expired") {
			c.JSON(http.StatusUnauthorized, gin.H{"code": "expired", "error": "Панель открыта давно. Закройте её и откройте из бота снова."})
			return
		}
		c.JSON(http.StatusUnauthorized, gin.H{"code": "signature", "error": "Не удалось проверить вход через Telegram. Откройте панель из бота снова."})
		return
	}
	ctx := c.Request.Context()
	var staff *adminauth.TelegramStaff
	if h.tgStaff != nil {
		if staff, err = h.tgStaff.StaffByTelegram(ctx, who.ID); err != nil {
			dto.Internal(c, err)
			return
		}
	}
	if staff == nil {
		logger.L().Warn("вход в панель из Telegram отклонён", zap.Int64("telegram_id", who.ID))
		c.JSON(http.StatusForbidden, gin.H{"code": "closed", "error": "Для этого аккаунта Telegram панель закрыта."})
		return
	}
	if !staff.Trusted(h.tgBotToken) {
		if req.Password == "" {
			c.JSON(http.StatusUnauthorized, gin.H{"code": "password_required", "error": "Введите пароль панели."})
			return
		}
		if !h.adminPasswordOK(c, staff.Phone, req.Password) {
			return
		}
	}
	tokens, err := h.uc.IssueTokens(ctx, &entity.User{ID: staff.UserID, Role: entity.RoleAdmin})
	if err != nil {
		dto.Internal(c, err)
		return
	}
	if err := h.tgStaff.StaffTelegramLogin(ctx, who.ID, adminauth.PassMark(staff.Login, h.tgBotToken)); err != nil {
		logger.L().Error("вход в панель из Telegram не записан", zap.Error(err)) // спросим пароль ещё раз
	}
	logger.L().Info("вход в панель из Telegram", zap.Int64("telegram_id", who.ID), zap.String("role", staff.Login.Role))
	dto.OK(c, gin.H{"access_token": tokens.AccessToken, "refresh_token": tokens.RefreshToken})
}

// PUT /api/v1/admin/me/password {current, password} — сотрудник меняет свой пароль.
// Прежний спрашиваем: открытый на чужом столе браузер не повод отдать панель.
func (h *AuthHandler) ChangeStaffPassword(c *gin.Context) {
	var req struct {
		Current  string `json:"current"`
		Password string `json:"password"`
	}
	if c.ShouldBindJSON(&req) != nil || h.tgStaff == nil {
		dto.BadRequest(c, "нужен пароль")
		return
	}
	ctx, id := c.Request.Context(), middleware.MustUserID(c)
	u, err := h.uc.GetUserByID(ctx, id)
	if err != nil {
		dto.Internal(c, err)
		return
	}
	hash, err := adminauth.HashStaff(req.Password)
	if err != nil {
		staffPasswordError(c, err)
		return
	}
	if h.passGuard.Blocked(u.Phone) {
		c.JSON(http.StatusTooManyRequests, gin.H{"error": "Слишком много неверных паролей. Попробуйте через 15 минут."})
		return
	}
	login, err := h.staff.StaffLogin(ctx, u.Phone)
	if err != nil {
		dto.Internal(c, err)
		return
	}
	if !adminauth.CheckStaff(login, req.Current) {
		h.passGuard.Fail(u.Phone)
		// Не 401: он значил бы, что сессия кончилась.
		c.JSON(http.StatusConflict, gin.H{"code": "current", "error": "Текущий пароль неверный."})
		return
	}
	h.passGuard.Success(u.Phone)
	if err := h.tgStaff.StaffSetPassword(ctx, id, hash); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			dto.BadRequest(c, "Сначала включите личные доступы в разделе \"Команда и доступ\".")
			return
		}
		dto.Internal(c, err)
		return
	}
	dto.OK(c, gin.H{"ok": true})
}
