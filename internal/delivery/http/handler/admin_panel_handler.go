package handler

import (
	"context"
	"errors"
	"os"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/truck-delivery/platform/internal/delivery/http/dto"
	"github.com/truck-delivery/platform/internal/delivery/http/middleware"
	"github.com/truck-delivery/platform/internal/domain/entity"
	"github.com/truck-delivery/platform/pkg/adminauth"
	"github.com/truck-delivery/platform/pkg/pagination"
)

// PanelSource — данные разделов панели: люди, карточки, журнал, состояние, команда.
type PanelSource interface {
	People(ctx context.Context, f entity.AdminPeopleFilter, limit, offset int, now time.Time) ([]entity.AdminPerson, int64, map[string]int64, error)
	Person(ctx context.Context, id uuid.UUID) (*entity.AdminPersonDetail, error)
	OrderDetail(ctx context.Context, id uuid.UUID) (*entity.AdminOrderDetail, error)
	AuditList(ctx context.Context, group string, limit, offset int) ([]entity.AuditEntry, int64, error)
	SystemFacts(ctx context.Context, now time.Time) (*entity.SystemFacts, error)
	StaleCounts(ctx context.Context, now time.Time, days []int) (map[string]int64, error)
	SetStaleRule(ctx context.Context, days int) error
	StaffRole(ctx context.Context, userID uuid.UUID) (string, bool, error)
	StaffList(ctx context.Context) ([]entity.StaffMember, error)
	StaffEnable(ctx context.Context, ownerID uuid.UUID) error
	StaffAdd(ctx context.Context, phone, fullName, staffRole, passHash string, addedBy uuid.UUID) (*entity.StaffMember, error)
	StaffSetRole(ctx context.Context, userID uuid.UUID, staffRole string) error
	StaffSetPassword(ctx context.Context, userID uuid.UUID, passHash string) error
	StaffRemove(ctx context.Context, userID uuid.UUID) error
}

// startedAt — когда запущен сервер: показывается в «Состоянии системы».
var startedAt = time.Now()

// staleOptions — сроки, которые предлагает правило для зависших заявок.
var staleOptions = []int{3, 7, 14, 30}

// GET /api/v1/admin/people — список людей с фильтрами.
func (h *OverviewHandler) People(c *gin.Context) {
	var pg pagination.Params
	_ = c.ShouldBindQuery(&pg)
	pg.Normalize()
	f := entity.AdminPeopleFilter{
		Role: c.Query("role"), Status: c.Query("status"), Docs: c.Query("docs"), Region: c.Query("region"),
		Seen: c.Query("seen"), Reg: c.Query("reg"), Body: c.Query("body"), Tons: c.Query("tons"),
		Trips: c.Query("trips"), Rating: c.Query("rating"), Kind: c.Query("kind"), Sort: c.Query("sort"), Q: c.Query("q"),
	}
	people, total, counts, err := h.src.People(c.Request.Context(), f, pg.Limit, pg.Offset(), time.Now())
	if err != nil {
		dto.Internal(c, err)
		return
	}
	dto.OK(c, gin.H{"people": people, "roles": counts, "pagination": pagination.NewResponse(pg.Page, pg.Limit, total)})
}

// GET /api/v1/admin/people/:id — карточка человека.
func (h *OverviewHandler) Person(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		dto.BadRequest(c, "invalid id")
		return
	}
	p, err := h.src.Person(c.Request.Context(), id)
	if err != nil {
		dto.Internal(c, err)
		return
	}
	if p == nil {
		dto.NotFound(c)
		return
	}
	dto.OK(c, p)
}

// GET /api/v1/admin/orders/:id — карточка заявки.
func (h *OverviewHandler) Order(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		dto.BadRequest(c, "invalid id")
		return
	}
	o, err := h.src.OrderDetail(c.Request.Context(), id)
	if err != nil {
		dto.Internal(c, err)
		return
	}
	if o == nil {
		dto.NotFound(c)
		return
	}
	dto.OK(c, o)
}

// GET /api/v1/admin/audit?group=orders — журнал действий.
func (h *OverviewHandler) Audit(c *gin.Context) {
	var pg pagination.Params
	_ = c.ShouldBindQuery(&pg)
	pg.Normalize()
	list, total, err := h.src.AuditList(c.Request.Context(), c.Query("group"), pg.Limit, pg.Offset())
	if err != nil {
		dto.Internal(c, err)
		return
	}
	dto.OK(c, gin.H{"entries": list, "pagination": pagination.NewResponse(pg.Page, pg.Limit, total)})
}

// GET /api/v1/admin/system — состояние системы.
func (h *OverviewHandler) System(c *gin.Context) {
	now := time.Now()
	facts, err := h.src.SystemFacts(c.Request.Context(), now)
	if err != nil {
		dto.Internal(c, err)
		return
	}
	counts, err := h.src.StaleCounts(c.Request.Context(), now, staleOptions)
	if err != nil {
		dto.Internal(c, err)
		return
	}
	set := func(keys ...string) bool {
		for _, k := range keys {
			if strings.TrimSpace(os.Getenv(k)) != "" {
				return true
			}
		}
		return false
	}
	dto.OK(c, gin.H{
		"facts":               facts,
		"stale_counts":        counts,
		"stale_options":       staleOptions,
		"sms_configured":      set("SMS_EMAIL") && set("SMS_PASSWORD"),
		"telegram_configured": set("TELEGRAM_BOT_TOKEN"),
		"push_configured":     set("FCM_CREDENTIALS_FILE", "GOOGLE_APPLICATION_CREDENTIALS", "FCM_CREDENTIALS_JSON"),
		"admin_password_set":  adminauth.Enabled(),
		"started_at":          startedAt,
		"checked_at":          now,
	})
}

// PUT /api/v1/admin/rules/stale — правило для зависших заявок. 0 — не закрывать.
func (h *OverviewHandler) PutStaleRule(c *gin.Context) {
	var req struct {
		Days int `json:"days"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		dto.BadRequest(c, "invalid body")
		return
	}
	ok := req.Days == 0
	for _, d := range staleOptions {
		ok = ok || req.Days == d
	}
	if !ok {
		dto.BadRequest(c, "days must be 0, 3, 7, 14 or 30")
		return
	}
	if err := h.src.SetStaleRule(c.Request.Context(), req.Days); err != nil {
		dto.Internal(c, err)
		return
	}
	dto.OK(c, gin.H{"days": req.Days})
}

func staffRoleOK(r string) bool {
	return r == "owner" || r == "admin" || r == "operator" || r == "viewer"
}

// GET /api/v1/admin/team — команда панели и роль того, кто спрашивает.
func (h *OverviewHandler) Team(c *gin.Context) {
	me := middleware.MustUserID(c)
	role, enabled, err := h.src.StaffRole(c.Request.Context(), me)
	if err != nil {
		dto.Internal(c, err)
		return
	}
	members, err := h.src.StaffList(c.Request.Context())
	if err != nil {
		dto.Internal(c, err)
		return
	}
	dto.OK(c, gin.H{"enabled": enabled, "me": gin.H{"id": me.String(), "staff_role": role}, "members": members})
}

// POST /api/v1/admin/team/enable — включить личные доступы; нажавший становится владельцем.
func (h *OverviewHandler) TeamEnable(c *gin.Context) {
	err := h.src.StaffEnable(c.Request.Context(), middleware.MustUserID(c))
	if errors.Is(err, entity.ErrStaffEnabled) {
		c.JSON(409, gin.H{"error": err.Error()})
		return
	}
	if err != nil {
		dto.Internal(c, err)
		return
	}
	dto.OK(c, gin.H{"enabled": true})
}

// POST /api/v1/admin/team — добавить сотрудника: номер, роль и его личный пароль.
func (h *OverviewHandler) TeamAdd(c *gin.Context) {
	var req struct {
		Phone     string `json:"phone"`
		FullName  string `json:"full_name"`
		StaffRole string `json:"staff_role"`
		Password  string `json:"password"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || !staffRoleOK(req.StaffRole) {
		dto.BadRequest(c, "нужны номер телефона и роль")
		return
	}
	if _, enabled, err := h.src.StaffRole(c.Request.Context(), middleware.MustUserID(c)); err != nil || !enabled {
		dto.BadRequest(c, "сначала включите личные доступы")
		return
	}
	hash, err := adminauth.HashStaff(req.Password)
	if err != nil {
		staffPasswordError(c, err)
		return
	}
	m, err := h.src.StaffAdd(c.Request.Context(), req.Phone, req.FullName, req.StaffRole, hash, middleware.MustUserID(c))
	if errors.Is(err, entity.ErrBadPhone) {
		dto.BadRequest(c, err.Error())
		return
	}
	if err != nil {
		dto.Internal(c, err)
		return
	}
	c.Set("audit_target", m.ID)
	dto.OK(c, m)
}

// PATCH /api/v1/admin/team/:id — сменить роль сотрудника.
func (h *OverviewHandler) TeamSetRole(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	var req struct {
		StaffRole string `json:"staff_role"`
	}
	if err != nil || c.ShouldBindJSON(&req) != nil || !staffRoleOK(req.StaffRole) {
		dto.BadRequest(c, "нужна роль")
		return
	}
	h.teamResult(c, h.src.StaffSetRole(c.Request.Context(), id, req.StaffRole))
}

// PUT /api/v1/admin/team/:id/password — задать сотруднику новый личный пароль.
func (h *OverviewHandler) TeamSetPassword(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	var req struct {
		Password string `json:"password"`
	}
	if err != nil || c.ShouldBindJSON(&req) != nil {
		dto.BadRequest(c, "нужен пароль")
		return
	}
	hash, err := adminauth.HashStaff(req.Password)
	if err != nil {
		staffPasswordError(c, err)
		return
	}
	h.teamResult(c, h.src.StaffSetPassword(c.Request.Context(), id, hash))
}

func staffPasswordError(c *gin.Context, err error) {
	if errors.Is(err, adminauth.ErrBadStaffPassword) {
		dto.BadRequest(c, err.Error())
		return
	}
	dto.Internal(c, err)
}

// DELETE /api/v1/admin/team/:id — убрать сотрудника и закрыть ему вход.
func (h *OverviewHandler) TeamRemove(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		dto.BadRequest(c, "invalid id")
		return
	}
	h.teamResult(c, h.src.StaffRemove(c.Request.Context(), id))
}

func (h *OverviewHandler) teamResult(c *gin.Context, err error) {
	switch {
	case errors.Is(err, entity.ErrLastOwner):
		c.JSON(409, gin.H{"error": err.Error()})
	case errors.Is(err, pgx.ErrNoRows):
		dto.NotFound(c)
	case err != nil:
		dto.Internal(c, err)
	default:
		dto.OK(c, gin.H{"ok": true})
	}
}
