package handler

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/truck-delivery/platform/internal/delivery/http/dto"
	"github.com/truck-delivery/platform/internal/delivery/http/middleware"
	"github.com/truck-delivery/platform/internal/domain/entity"
	"github.com/truck-delivery/platform/internal/domain/repository"
	"github.com/truck-delivery/platform/pkg/pagination"
)

type SupportHandler struct {
	repo repository.SupportRepository
}

func NewSupportHandler(repo repository.SupportRepository) *SupportHandler {
	return &SupportHandler{repo: repo}
}

func ticketJSON(t *entity.SupportTicket) gin.H {
	return gin.H{
		"id":          t.ID.String(),
		"user_id":     t.UserID.String(),
		"subject":     t.Subject,
		"message":     t.Message,
		"status":      t.Status,
		"admin_reply": t.AdminReply,
		"created_at":  t.CreatedAt.Format(time.RFC3339),
	}
}

func (h *SupportHandler) Create(c *gin.Context) {
	var req struct {
		Subject string `json:"subject" binding:"required,min=2,max=160"`
		Message string `json:"message" binding:"required,min=2"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		dto.BadRequest(c, err.Error())
		return
	}
	t := entity.NewSupportTicket(middleware.MustUserID(c), req.Subject, req.Message)
	if err := h.repo.Create(c.Request.Context(), t); err != nil {
		dto.Internal(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"data": ticketJSON(t)})
}

func (h *SupportHandler) ListMy(c *gin.Context) {
	tickets, err := h.repo.ListByUser(c.Request.Context(), middleware.MustUserID(c))
	if err != nil {
		dto.Internal(c, err)
		return
	}
	out := make([]gin.H, 0, len(tickets))
	for _, t := range tickets {
		out = append(out, ticketJSON(t))
	}
	dto.OK(c, out)
}

func (h *SupportHandler) AdminList(c *gin.Context) {
	var pg pagination.Params
	_ = c.ShouldBindQuery(&pg)
	pg.Normalize()
	tickets, err := h.repo.ListAll(c.Request.Context(), pg.Limit, pg.Offset())
	if err != nil {
		dto.Internal(c, err)
		return
	}
	out := make([]gin.H, 0, len(tickets))
	for _, t := range tickets {
		out = append(out, ticketJSON(t))
	}
	dto.OK(c, out)
}

func (h *SupportHandler) AdminUpdate(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		dto.BadRequest(c, "invalid ticket id")
		return
	}
	var req struct {
		Status     *string `json:"status"`
		AdminReply *string `json:"admin_reply"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		dto.BadRequest(c, err.Error())
		return
	}
	t, err := h.repo.GetByID(c.Request.Context(), id)
	if err != nil {
		dto.NotFound(c)
		return
	}
	if req.Status != nil {
		t.Status = *req.Status
	}
	if req.AdminReply != nil {
		t.AdminReply = req.AdminReply
	}
	if err := h.repo.Update(c.Request.Context(), t); err != nil {
		dto.Internal(c, err)
		return
	}
	dto.OK(c, ticketJSON(t))
}
