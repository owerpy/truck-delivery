package middleware

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/truck-delivery/platform/internal/domain/entity"
)

// CtxStaffRole — роль сотрудника в панели: owner, admin, operator, viewer.
const CtxStaffRole = "staff_role"

// AuditSink — куда пишется журнал действий.
type AuditSink interface {
	AuditAdd(ctx context.Context, actorID uuid.UUID, action, targetID string, details map[string]any) error
}

// StaffSource — откуда берётся роль сотрудника.
type StaffSource interface {
	StaffRole(ctx context.Context, userID uuid.UUID) (role string, enabled bool, err error)
}

func isRead(method string) bool {
	return method == http.MethodGet || method == http.MethodHead || method == http.MethodOptions
}

// staffAllows — что роли разрешено менять. Смотреть могут все, кто в команде.
func staffAllows(role, method, path string) bool {
	if isRead(method) || strings.HasSuffix(path, "/admin/me/password") {
		return true // смотреть и менять свой пароль может каждый в команде
	}
	switch role {
	case "owner":
		return true
	case "admin":
		return !strings.Contains(path, "/admin/team") && !strings.Contains(path, "/admin/broadcasts") && !strings.Contains(path, "/admin/rules") &&
			!strings.Contains(path, "/admin/app/releases")
	case "operator":
		return strings.Contains(path, "/admin/documents") || strings.Contains(path, "/admin/support")
	}
	return false
}

func staffDeny(c *gin.Context, msg string) {
	c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": msg})
}

// StaffAccess — доступ к панели по роли сотрудника. Пока личные доступы
// не включены, каждый администратор считается владельцем, как и раньше.
func StaffAccess(src StaffSource) gin.HandlerFunc {
	return func(c *gin.Context) {
		role, enabled, err := src.StaffRole(c.Request.Context(), MustUserID(c))
		if err != nil {
			c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "не удалось проверить доступ"})
			return
		}
		c.Set(CtxStaffRole, role)
		if !enabled {
			c.Next()
			return
		}
		if role == "" {
			staffDeny(c, "Вас нет в команде панели. Попросите владельца добавить вас в разделе \"Команда и доступ\".")
			return
		}
		if !staffAllows(role, c.Request.Method, c.FullPath()) {
			staffDeny(c, "Для вашей роли это действие закрыто.")
			return
		}
		c.Next()
	}
}

// StaffWrite — для общих адресов, которыми пользуются и заказчики, и сотрудники
// (отмена заявки, подтверждение водителя): сотруднику нужна роль с правом менять заявки.
func StaffWrite(src StaffSource) gin.HandlerFunc {
	return func(c *gin.Context) {
		if MustRole(c) != entity.RoleAdmin {
			c.Next()
			return
		}
		role, enabled, err := src.StaffRole(c.Request.Context(), MustUserID(c))
		if err != nil {
			c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "не удалось проверить доступ"})
			return
		}
		if enabled && role != "owner" && role != "admin" {
			staffDeny(c, "Для вашей роли это действие закрыто.")
			return
		}
		c.Next()
	}
}

// auditKeys — какие поля запроса попадают в журнал. Только короткие и не секретные:
// причина, новое состояние, числа настроек. Тексты ответов и файлы в журнал не идут.
var auditKeys = []string{"reason", "status", "orders", "trips", "drivers", "days", "staff_role", "phone",
	"full_name", "platform", "version", "channel", "is_active", "note",
	"name_ru", "hidden", "link", "when"}

func clip(v any) any {
	if s, ok := v.(string); ok && len([]rune(s)) > 200 {
		return string([]rune(s)[:200]) + "…"
	}
	return v
}

// Audit записывает в журнал каждое удавшееся изменение, сделанное из панели.
func Audit(sink AuditSink) gin.HandlerFunc {
	return func(c *gin.Context) {
		if isRead(c.Request.Method) {
			c.Next()
			return
		}
		var body []byte
		if c.Request.Body != nil && c.Request.ContentLength > 0 && c.Request.ContentLength <= 64<<10 &&
			strings.HasPrefix(c.GetHeader("Content-Type"), "application/json") {
			body, _ = io.ReadAll(io.LimitReader(c.Request.Body, 64<<10))
			c.Request.Body = io.NopCloser(bytes.NewReader(body))
		}
		c.Next()
		if c.Writer.Status() >= 400 {
			return
		}
		details := map[string]any{}
		if len(body) > 0 {
			var m map[string]any
			if json.Unmarshal(body, &m) == nil {
				for _, k := range auditKeys {
					if v, ok := m[k]; ok {
						details[k] = clip(v)
					}
				}
			}
		}
		target := c.Param("id")
		if v, ok := c.Get("audit_target"); ok {
			if s, _ := v.(string); s != "" {
				target = s
			}
		}
		actor := MustUserID(c)
		action := c.Request.Method + " " + c.FullPath()
		// Запись не должна задерживать ответ и пропадать, если клиент закрыл соединение.
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_ = sink.AuditAdd(ctx, actor, action, target, details)
		}()
	}
}
