package handler

import (
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/truck-delivery/platform/internal/delivery/http/dto"
	"github.com/truck-delivery/platform/internal/domain/repository"
)

// Разбор заявок на удаление аккаунта.
//
// Заявку подают с сайта — у человека приложение уже удалено, и подтвердить
// его по коду нечем. Поэтому заявки разбирает администратор вручную: видит
// номер, видит найденные по нему аккаунты и решает, какие удалить.
//
// Google даёт на это 30 дней с момента заявки, поэтому в панели у раздела
// есть счётчик необработанных — чтобы о них нельзя было забыть.

type DeletionHandler struct {
	users repository.UserRepository
}

func NewDeletionHandler(users repository.UserRepository) *DeletionHandler {
	return &DeletionHandler{users: users}
}

// GET /api/v1/admin/deletion-requests?status=new
func (h *DeletionHandler) List(c *gin.Context) {
	status := strings.TrimSpace(c.Query("status"))
	items, err := h.users.ListDeletionRequests(c.Request.Context(), status, 0)
	if err != nil {
		dto.Internal(c, err)
		return
	}
	newCount, _ := h.users.CountNewDeletionRequests(c.Request.Context())

	out := make([]gin.H, 0, len(items))
	for _, d := range items {
		matches := make([]gin.H, 0, len(d.Matches))
		for _, m := range d.Matches {
			matches = append(matches, gin.H{
				"user_id": m.UserID.String(), "role": m.Role, "full_name": m.FullName,
			})
		}
		item := gin.H{
			"id": d.ID.String(), "phone": d.Phone, "note": d.Note,
			"status": d.Status, "created_at": d.CreatedAt.Format(time.RFC3339),
			"matches": matches,
		}
		if d.ProcessedAt != nil {
			item["processed_at"] = d.ProcessedAt.Format(time.RFC3339)
		}
		out = append(out, item)
	}
	dto.OK(c, gin.H{"requests": out, "new_count": newCount})
}

// PATCH /api/v1/admin/deletion-requests/:id  {"status":"done"|"rejected"}
func (h *DeletionHandler) SetStatus(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		dto.BadRequest(c, "неверный идентификатор заявки")
		return
	}
	var req struct {
		Status string `json:"status" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		dto.BadRequest(c, "укажите статус")
		return
	}
	if req.Status != "done" && req.Status != "rejected" && req.Status != "new" {
		dto.BadRequest(c, "статус может быть new, done или rejected")
		return
	}
	if err := h.users.SetDeletionRequestStatus(c.Request.Context(), id, req.Status); err != nil {
		dto.Internal(c, err)
		return
	}
	dto.OK(c, gin.H{"status": req.Status})
}

// POST /api/v1/admin/deletion-requests/:id/execute  {"user_id":"…"}
//
// Удаляет один из найденных по номеру аккаунтов. Удаляем по одному, а не всё
// скопом: на один номер бывают и заказчик, и водитель, и человек мог просить
// убрать только один из них.
func (h *DeletionHandler) Execute(c *gin.Context) {
	reqID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		dto.BadRequest(c, "неверный идентификатор заявки")
		return
	}
	var body struct {
		UserID string `json:"user_id" binding:"required"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		dto.BadRequest(c, "укажите аккаунт")
		return
	}
	userID, err := uuid.Parse(body.UserID)
	if err != nil {
		dto.BadRequest(c, "неверный идентификатор аккаунта")
		return
	}

	ctx := c.Request.Context()
	if err := h.users.DeleteAccount(ctx, userID); err != nil {
		dto.Internal(c, err)
		return
	}

	// Если по номеру больше нечего удалять — закрываем заявку сами.
	remaining := 0
	if items, lerr := h.users.ListDeletionRequests(ctx, "", 0); lerr == nil {
		for _, d := range items {
			if d.ID == reqID {
				remaining = len(d.Matches)
				break
			}
		}
	}
	if remaining == 0 {
		_ = h.users.SetDeletionRequestStatus(ctx, reqID, "done")
	}
	dto.OK(c, gin.H{"deleted": true, "remaining": remaining})
}
