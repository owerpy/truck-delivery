package handler

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/truck-delivery/platform/pkg/adminauth"
	"github.com/truck-delivery/platform/pkg/logger"
	"github.com/truck-delivery/platform/pkg/tgauth"

	"github.com/gin-gonic/gin"
	"github.com/truck-delivery/platform/internal/delivery/http/dto"
	"github.com/truck-delivery/platform/internal/delivery/http/middleware"
	"github.com/truck-delivery/platform/internal/domain/entity"
	domainerrors "github.com/truck-delivery/platform/internal/domain/errors"
	authUC "github.com/truck-delivery/platform/internal/usecase/auth"
	"go.uber.org/zap"
)

type AuthHandler struct {
	uc         authUC.UseCase
	tgBotToken string
	botName    string // имя бота без @ — для ссылки "получить код в Telegram"

	staff     StaffLoginSource
	passGuard *adminauth.Guard
	tgNames   TelegramNames
	tgStaff   TelegramStaffSource
}

// TelegramNames — где храним ники Telegram.
type TelegramNames interface {
	SaveUsername(ctx context.Context, telegramID int64, username string) error
}

// SetTelegramNames включает запись ника при входе из мини-аппа.
func (h *AuthHandler) SetTelegramNames(n TelegramNames) *AuthHandler {
	h.tgNames = n
	return h
}

// StaffLoginSource — откуда берётся личный пароль сотрудника панели.
type StaffLoginSource interface {
	StaffLogin(ctx context.Context, phone string) (adminauth.StaffLogin, error)
}

// SetStaffLogin включает личные пароли сотрудников панели.
func (h *AuthHandler) SetStaffLogin(src StaffLoginSource) *AuthHandler {
	h.staff = src
	return h
}

func NewAuthHandler(uc authUC.UseCase, telegramBotToken string) *AuthHandler {
	return &AuthHandler{uc: uc, tgBotToken: telegramBotToken,
		passGuard: adminauth.NewGuard(10, 15*time.Minute)}
}

// SetBotUsername задаёт имя бота: без него ссылку на бота собрать не из чего.
func (h *AuthHandler) SetBotUsername(name string) *AuthHandler {
	h.botName = strings.TrimPrefix(strings.TrimSpace(name), "@")
	return h
}

// botLink — ссылка на бота с меткой входа: по ней бот понимает, какой номер
// ждёт приложение. Без метки — просто ссылка на бота.
func (h *AuthHandler) botLink(token string) string {
	if h.botName == "" {
		return ""
	}
	if token == "" {
		return "https://t.me/" + h.botName
	}
	return "https://t.me/" + h.botName + "?start=" + authUC.TelegramStartPrefix + token
}

// POST /api/v1/auth/send-otp
func (h *AuthHandler) SendOTP(c *gin.Context) {
	var req dto.SendOTPRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		dto.BadRequest(c, err.Error())
		return
	}
	if parseAuthRole(req.Role) == entity.RoleAdmin {
		req.Phone = panelPhone(req.Phone)
	}
	sent, err := h.uc.SendOTP(c.Request.Context(), req.Phone, parseAuthRole(req.Role), req.Channel)
	if err != nil {
		h.sendOTPError(c, req.Phone, err)
		return
	}
	// Сообщаем, куда ушёл код: иначе человек будет ждать SMS,
	// пока сообщение лежит в Telegram.
	out := gin.H{"message": "otp sent", "channel": sent.Channel}
	if sent.SMSFailed {
		// SMS не ушло — код отправлен в Telegram. Приложение говорит об этом прямо.
		out["sms_failed"] = true
		logger.L().Warn("SMS не ушло — код отправлен в Telegram", zap.String("phone", maskPhone(req.Phone)))
	}
	dto.OK(c, out)
}

// sendOTPError — понятный ответ вместо "ошибка сервера". code — для
// приложения (оно пишет фразу на языке человека), error — для старых версий,
// которые показывают текст сервера как есть.
func (h *AuthHandler) sendOTPError(c *gin.Context, phone string, err error) {
	var rl *authUC.RateLimitError
	var de *authUC.DeliveryError
	var tl *authUC.TelegramLinkError
	switch {
	case errors.As(err, &tl):
		// SMS не ушло (или человек сам попросил Telegram), а номер с ботом не
		// связан. Отдаём ссылку на бота: поделится номером — код придёт туда.
		status, msg := http.StatusBadGateway, "Не удалось отправить SMS. Сейчас код отправляем в Telegram: "
		switch tl.Reason {
		case "sms_unavailable":
			status, msg = http.StatusServiceUnavailable, "Отправка SMS пока недоступна. Сейчас код отправляем в Telegram: "
		case "telegram_link_required":
			status, msg = http.StatusConflict, "Этот номер ещё не связан с нашим Telegram-ботом. Чтобы получить код: "
		}
		where := "нашего Telegram-бота"
		if h.botName != "" {
			where = "в Telegram бота @" + h.botName
		}
		msg += "откройте " + where + " и поделитесь номером – код придёт туда. " +
			"Номер в Telegram должен совпадать с введённым."
		if tl.Err != nil {
			logger.L().Error("SMS с кодом не доставлено — предложен вход через Telegram",
				zap.String("phone", maskPhone(phone)), zap.String("reason", tl.Reason), zap.Error(tl.Err))
		} else {
			logger.L().Info("код запрошен в Telegram, номер с ботом не связан",
				zap.String("phone", maskPhone(phone)))
		}
		out := gin.H{"error": msg, "code": tl.Reason, "telegram": "link_required"}
		if link := h.botLink(tl.Token); link != "" {
			out["bot_link"] = link
			out["bot_username"] = h.botName
		}
		c.JSON(status, out)
	case errors.As(err, &rl):
		secs := int(rl.RetryAfter.Round(time.Second) / time.Second)
		if secs < 1 {
			secs = 1
		}
		msg := "Код уже отправлен. Повторить можно через " + humanWait(secs) + "."
		if rl.Reason != "cooldown" {
			msg = "Слишком много SMS на этот номер. Попробуйте через " + humanWait(secs) +
				" или войдите через Telegram-бота."
		}
		logger.L().Warn("лимит отправки кода",
			zap.String("phone", maskPhone(phone)), zap.String("reason", string(rl.Reason)))
		c.Header("Retry-After", strconv.Itoa(secs))
		c.JSON(http.StatusTooManyRequests, gin.H{
			"error": msg, "code": "rate_limited", "reason": string(rl.Reason), "retry_after": secs})
	case errors.Is(err, authUC.ErrSMSUnavailable):
		logger.L().Warn("SMS не подключены — код по SMS не отправлен",
			zap.String("phone", maskPhone(phone)))
		c.JSON(http.StatusServiceUnavailable, gin.H{
			"error": "Отправка SMS пока недоступна. Войдите через Telegram-бота: " +
				"поделитесь в нём номером, и код придёт туда.",
			"code": "sms_unavailable"})
	case errors.As(err, &de):
		logger.L().Error("SMS с кодом не доставлено",
			zap.String("phone", maskPhone(phone)), zap.Error(de.Err))
		c.JSON(http.StatusBadGateway, gin.H{
			"error": "Не удалось отправить SMS. Попробуйте ещё раз через минуту " +
				"или войдите через Telegram-бота.",
			"code": "sms_failed"})
	default:
		dto.Internal(c, err)
	}
}

// humanWait — "45 сек." или "3 мин." для текста ошибки.
func humanWait(secs int) string {
	if secs < 60 {
		return strconv.Itoa(secs) + " сек."
	}
	if secs < 3600 {
		return strconv.Itoa((secs+59)/60) + " мин."
	}
	return strconv.Itoa((secs+3599)/3600) + " ч."
}

// POST /api/v1/auth/verify-otp
func (h *AuthHandler) VerifyOTP(c *gin.Context) {
	var req dto.VerifyOTPRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		dto.BadRequest(c, err.Error())
		return
	}

	// Вход администратора: кроме кода нужен пароль. Код — это владение
	// номером, пароль — второй рубеж: одного угнанного Telegram или SIM
	// для входа в панель недостаточно.
	if parseAuthRole(req.Role) == entity.RoleAdmin {
		req.Phone = panelPhone(req.Phone)
		if !h.adminPasswordOK(c, req.Phone, req.Password) {
			return
		}
	}

	tokens, err := h.uc.VerifyOTP(c.Request.Context(), req.Phone, req.Code, parseAuthRole(req.Role))
	if err != nil {
		if domainerrors.Is(err, domainerrors.ErrOTPInvalid) {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid or expired otp"})
			return
		}
		if domainerrors.Is(err, domainerrors.ErrTooManyAttempts) {
			c.JSON(http.StatusTooManyRequests, gin.H{
				"error": "Слишком много неверных кодов. Попробуйте через 15 минут."})
			return
		}
		if domainerrors.Is(err, domainerrors.ErrForbidden) {
			c.JSON(http.StatusForbidden, gin.H{"error": "Вход для этого номера закрыт."})
			return
		}
		dto.Internal(c, err)
		return
	}

	dto.OK(c, gin.H{
		"access_token":  tokens.AccessToken,
		"refresh_token": tokens.RefreshToken,
		"is_registered": tokens.IsRegistered,
	})
}

// panelPhone приводит номер к виду +998XXXXXXXXX: в панели его набирают
// с пробелами или без кода страны, а в базе он хранится слитно.
func panelPhone(raw string) string {
	d := strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, raw)
	if len(d) == 9 {
		d = "998" + d
	}
	if len(d) != 12 || !strings.HasPrefix(d, "998") {
		return strings.TrimSpace(raw)
	}
	return "+" + d
}

// adminPasswordOK проверяет пароль входа в панель и сам отвечает, если нельзя.
func (h *AuthHandler) adminPasswordOK(c *gin.Context, phone, password string) bool {
	if h.passGuard.Blocked(phone) {
		c.JSON(http.StatusTooManyRequests, gin.H{
			"error": "Слишком много неверных паролей. Попробуйте через 15 минут."})
		return false
	}
	var login adminauth.StaffLogin
	if h.staff != nil {
		var err error
		if login, err = h.staff.StaffLogin(c.Request.Context(), phone); err != nil {
			dto.Internal(c, err)
			return false
		}
	}
	if login.UsesShared() && !adminauth.Enabled() {
		logger.L().Error("вход админа отключён: не задан ADMIN_PASSWORD")
		c.JSON(http.StatusForbidden, gin.H{
			"error": "вход администратора не настроен: задайте ADMIN_PASSWORD на сервере"})
		return false
	}
	if !adminauth.CheckStaff(login, password) {
		h.passGuard.Fail(phone)
		logger.L().Warn("неверный пароль входа в панель", zap.String("phone", maskPhone(phone)))
		// Один ответ для всех: по нему нельзя понять, есть ли номер в команде.
		c.JSON(http.StatusUnauthorized, gin.H{
			"error": "Неверный пароль. Если забыли его, попросите владельца панели задать новый."})
		return false
	}
	h.passGuard.Success(phone)
	return true
}

// POST /api/v1/auth/register/customer
func (h *AuthHandler) RegisterCustomer(c *gin.Context) {
	var req dto.RegisterCustomerRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		dto.BadRequest(c, err.Error())
		return
	}

	user, err := h.uc.RegisterCustomer(c.Request.Context(), authUC.RegisterCustomerInput{
		Phone:       req.Phone,
		FullName:    req.FullName,
		CompanyName: req.CompanyName,
		Region:      req.Region,
		UserType:    entity.UserType(req.UserType),
	})
	if err != nil {
		if domainerrors.Is(err, domainerrors.ErrAlreadyExists) {
			c.JSON(http.StatusConflict, gin.H{"error": "phone already registered"})
			return
		}
		if domainerrors.Is(err, domainerrors.ErrUnauthorized) {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "otp verification required"})
			return
		}
		dto.Internal(c, err)
		return
	}

	tokens, terr := h.uc.IssueTokens(c.Request.Context(), user)
	if terr != nil {
		dto.Internal(c, terr)
		return
	}
	dto.Created(c, gin.H{
		"user_id":       user.ID,
		"access_token":  tokens.AccessToken,
		"refresh_token": tokens.RefreshToken,
	})
}

// POST /api/v1/auth/register/driver
func (h *AuthHandler) RegisterDriver(c *gin.Context) {
	var req dto.RegisterDriverRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		dto.BadRequest(c, err.Error())
		return
	}

	vType := entity.VehicleType(req.VehicleType)
	if !vType.Valid() {
		dto.BadRequest(c, "неизвестный тип кузова: "+req.VehicleType)
		return
	}

	user, err := h.uc.RegisterDriver(c.Request.Context(), authUC.RegisterDriverInput{
		Phone:       req.Phone,
		FullName:    req.FullName,
		Region:      req.Region,
		LicenseNo:   req.LicenseNo,
		VehicleType: vType,
		CapacityKg:  req.CapacityKg,
		VolumeM3:    req.VolumeM3,
		PlateNumber: req.PlateNumber,
		Model:       req.Model,
	})
	if err != nil {
		if domainerrors.Is(err, domainerrors.ErrAlreadyExists) {
			c.JSON(http.StatusConflict, gin.H{"error": "phone already registered"})
			return
		}
		if domainerrors.Is(err, domainerrors.ErrUnauthorized) {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "otp verification required"})
			return
		}
		dto.Internal(c, err)
		return
	}

	tokens, terr := h.uc.IssueTokens(c.Request.Context(), user)
	if terr != nil {
		dto.Internal(c, terr)
		return
	}
	dto.Created(c, gin.H{
		"user_id":       user.ID,
		"access_token":  tokens.AccessToken,
		"refresh_token": tokens.RefreshToken,
	})
}

// POST /api/v1/auth/register/fleet-owner
func (h *AuthHandler) RegisterFleetOwner(c *gin.Context) {
	var req dto.RegisterFleetOwnerRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		dto.BadRequest(c, err.Error())
		return
	}

	user, err := h.uc.RegisterFleetOwner(c.Request.Context(), authUC.RegisterFleetOwnerInput{
		Phone:       req.Phone,
		FullName:    req.FullName,
		CompanyName: req.CompanyName,
		Region:      req.Region,
	})
	if err != nil {
		if domainerrors.Is(err, domainerrors.ErrAlreadyExists) {
			c.JSON(http.StatusConflict, gin.H{"error": "phone already registered"})
			return
		}
		if domainerrors.Is(err, domainerrors.ErrUnauthorized) {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "otp verification required"})
			return
		}
		dto.Internal(c, err)
		return
	}

	tokens, terr := h.uc.IssueTokens(c.Request.Context(), user)
	if terr != nil {
		dto.Internal(c, terr)
		return
	}
	dto.Created(c, gin.H{
		"user_id":       user.ID,
		"access_token":  tokens.AccessToken,
		"refresh_token": tokens.RefreshToken,
	})
}

// POST /api/v1/auth/refresh
func (h *AuthHandler) Refresh(c *gin.Context) {
	var req dto.RefreshRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		dto.BadRequest(c, err.Error())
		return
	}

	tokens, err := h.uc.RefreshToken(c.Request.Context(), req.RefreshToken)
	if err != nil {
		dto.Unauthorized(c)
		return
	}

	dto.OK(c, dto.TokenResponse{
		AccessToken:  tokens.AccessToken,
		RefreshToken: tokens.RefreshToken,
	})
}

// GET /api/v1/me — текущий пользователь (ФИО, телефон, роль и т.д.).
func (h *AuthHandler) Me(c *gin.Context) {
	userID := middleware.MustUserID(c)
	u, err := h.uc.GetUserByID(c.Request.Context(), userID)
	if err != nil {
		dto.NotFound(c)
		return
	}
	company := ""
	if u.CompanyName != nil {
		company = *u.CompanyName
	}
	dto.OK(c, gin.H{
		"id":           u.ID.String(),
		"full_name":    u.FullName,
		"phone":        u.Phone,
		"role":         string(u.Role),
		"company_name": company,
		"region":       u.Region,
		"invite_code":  u.InviteCode,
	})
}

// PATCH /api/v1/me — обновить свои данные (ФИО, компания, регион).
func (h *AuthHandler) UpdateMe(c *gin.Context) {
	userID := middleware.MustUserID(c)
	var req struct {
		FullName    string `json:"full_name"`
		CompanyName string `json:"company_name"`
		Region      string `json:"region"`
		Phone       string `json:"phone"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		dto.BadRequest(c, err.Error())
		return
	}
	var company *string
	if req.CompanyName != "" {
		cn := req.CompanyName
		company = &cn
	}
	u, err := h.uc.UpdateProfile(c.Request.Context(), userID, req.FullName, company, req.Region, req.Phone)
	if err != nil {
		if domainerrors.Is(err, domainerrors.ErrAlreadyExists) {
			c.JSON(http.StatusConflict, gin.H{"error": "phone already registered"})
			return
		}
		dto.Internal(c, err)
		return
	}
	companyOut := ""
	if u.CompanyName != nil {
		companyOut = *u.CompanyName
	}
	dto.OK(c, gin.H{
		"id":           u.ID.String(),
		"full_name":    u.FullName,
		"phone":        u.Phone,
		"role":         string(u.Role),
		"company_name": companyOut,
		"region":       u.Region,
		"invite_code":  u.InviteCode,
	})
}

// POST /api/v1/me/invite-code — сгенерировать новый код приглашения.
// Членство в автопарке при этом НЕ меняется.
func (h *AuthHandler) RefreshInviteCode(c *gin.Context) {
	userID := middleware.MustUserID(c)
	code, err := h.uc.RefreshInviteCode(c.Request.Context(), userID)
	if err != nil {
		dto.Internal(c, err)
		return
	}
	dto.OK(c, gin.H{"invite_code": code})
}

// parseAuthRole — валидирует роль из запроса входа. Пусто/неизвестное → заказчик.
// Регистрироваться и входить можно только как заказчик, водитель или владелец.
// maskPhone — в лог пишем только хвост номера, чтобы не светить его целиком.
func maskPhone(p string) string {
	if len(p) <= 4 {
		return "***"
	}
	return "***" + p[len(p)-4:]
}

// tokenPrefix — часть токена до двоеточия (id бота). По ней видно,
// тем ли ботом подписаны данные, при этом сам секрет в лог не попадает.
func tokenPrefix(t string) string {
	if i := strings.Index(t, ":"); i > 0 {
		return t[:i]
	}
	return ""
}

func parseAuthRole(raw string) entity.Role {
	switch entity.Role(raw) {
	case entity.RoleDriver:
		return entity.RoleDriver
	case entity.RoleFleetOwner:
		return entity.RoleFleetOwner
	case entity.RoleCustomer:
		return entity.RoleCustomer
	case entity.RoleAdmin:
		return entity.RoleAdmin
	default:
		// Пусто/неизвестно (старое приложение) — вернём пустую роль,
		// usecase найдёт аккаунт по телефону (обратная совместимость).
		return ""
	}
}

// POST /api/v1/auth/telegram — вход из Telegram Mini App по initData.
func (h *AuthHandler) TelegramAuth(c *gin.Context) {
	var req struct {
		InitData string `json:"init_data" binding:"required"`
		Role     string `json:"role"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		dto.BadRequest(c, "init_data is required")
		return
	}
	tgUser, err := tgauth.ValidateUser(req.InitData, h.tgBotToken, 24*time.Hour)
	if err != nil {
		// Причины разные, а сообщение было одно — не понять, что чинить.
		// Пишем в лог подробность: подпись (чаще всего токен бота не тот,
		// под которым открыт мини-апп) или устаревшие данные открытия.
		reason := "signature"
		if strings.Contains(err.Error(), "expired") {
			reason = "expired"
		}
		logger.L().Warn("telegram init data отклонена",
			zap.String("reason", reason),
			zap.Int("token_len", len(h.tgBotToken)),
			zap.String("token_prefix", tokenPrefix(h.tgBotToken)))
		c.JSON(http.StatusUnauthorized, gin.H{
			"error": "invalid telegram init data", "reason": reason})
		return
	}
	tokens, err := h.uc.TelegramAuth(c.Request.Context(), tgUser.ID, parseAuthRole(req.Role))
	if err != nil {
		if errors.Is(err, authUC.ErrContactNotShared) {
			c.JSON(http.StatusConflict, gin.H{"error": "share_contact_required"})
			return
		}
		if domainerrors.Is(err, domainerrors.ErrForbidden) {
			c.JSON(http.StatusForbidden, gin.H{"error": "Вход для этого номера закрыт."})
			return
		}
		dto.Internal(c, err)
		return
	}
	// Ник нужен только панели: если не записался, вход это не ломает.
	if h.tgNames != nil {
		_ = h.tgNames.SaveUsername(c.Request.Context(), tgUser.ID, tgUser.Username)
	}
	c.JSON(http.StatusOK, gin.H{"data": gin.H{
		"access_token":  tokens.AccessToken,
		"refresh_token": tokens.RefreshToken,
	}})
}

// DeleteMe — удаление собственного аккаунта (DELETE /api/v1/me).
//
// Требование Google Play: если в приложении можно зарегистрироваться, должна
// быть и возможность удалиться — прямо из приложения, без писем в поддержку.
func (h *AuthHandler) DeleteMe(c *gin.Context) {
	userID := middleware.MustUserID(c)
	if err := h.uc.DeleteAccount(c.Request.Context(), userID); err != nil {
		if domainerrors.Is(err, domainerrors.ErrNotFound) {
			dto.NotFound(c)
			return
		}
		dto.Internal(c, err)
		return
	}
	dto.OK(c, gin.H{"deleted": true})
}

// RequestDeletion — заявка на удаление с сайта (POST /api/v1/account/delete-request).
//
// Вторая половина требования Google: удаление должно запрашиваться и без
// установки приложения. Подтвердить человека здесь нечем, поэтому заявка
// просто регистрируется, а разбирают её вручную.
func (h *AuthHandler) RequestDeletion(c *gin.Context) {
	var req struct {
		Phone string `json:"phone" binding:"required,min=9,max=20"`
		Note  string `json:"note"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		dto.BadRequest(c, "укажите номер телефона")
		return
	}
	if len(req.Note) > 1000 {
		req.Note = req.Note[:1000]
	}
	if err := h.uc.RequestDeletion(c.Request.Context(), req.Phone, req.Note); err != nil {
		dto.Internal(c, err)
		return
	}
	dto.OK(c, gin.H{"accepted": true})
}
