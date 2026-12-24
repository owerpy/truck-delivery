package handler

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/truck-delivery/platform/internal/delivery/http/dto"
	"github.com/truck-delivery/platform/internal/delivery/http/middleware"
	"github.com/truck-delivery/platform/internal/domain/entity"
	"github.com/truck-delivery/platform/internal/domain/repository"
)

// supportNotifier сообщает человеку, что поддержка ответила.
type supportNotifier interface {
	NotifyUser(ctx context.Context, userID uuid.UUID, title, body string, data map[string]string)
}

type SupportHandler struct {
	repo   repository.SupportRepository
	users  repository.UserRepository
	notify supportNotifier
}

func NewSupportHandler(repo repository.SupportRepository, users repository.UserRepository) *SupportHandler {
	return &SupportHandler{repo: repo, users: users}
}

// SetNotifier подключает уведомления об ответе поддержки.
func (h *SupportHandler) SetNotifier(n supportNotifier) *SupportHandler {
	h.notify = n
	return h
}

// Тексты ошибок читает человек в приложении, поэтому они на его языке, а не от валидатора.
const (
	errTicketText  = "Напишите тему и текст обращения: хотя бы по два знака."
	errMessageText = "Напишите текст сообщения: хотя бы два знака."
	maxSubject     = 160
	maxMessage     = 4000
)

func ticketJSON(t *entity.SupportTicket) gin.H {
	msgs := make([]gin.H, 0, len(t.Messages))
	for _, m := range t.Messages {
		msgs = append(msgs, gin.H{
			"id":         m.ID.String(),
			"from_admin": m.FromAdmin,
			"body":       m.Body,
			"created_at": m.CreatedAt.Format(time.RFC3339),
		})
	}
	return gin.H{
		"id":          t.ID.String(),
		"user_id":     t.UserID.String(),
		"subject":     t.Subject,
		"message":     t.Message,
		"status":      t.Status,
		"admin_reply": t.AdminReply,
		"messages":    msgs,
		"created_at":  t.CreatedAt.Format(time.RFC3339),
		"updated_at":  t.UpdatedAt.Format(time.RFC3339),
	}
}

// clean обрезает пробелы и слишком длинный текст; ok — в тексте хотя бы два знака.
func clean(s string, max int) (string, bool) {
	s = strings.TrimSpace(s)
	if utf8.RuneCountInString(s) > max {
		s = string([]rune(s)[:max])
	}
	return s, utf8.RuneCountInString(s) >= 2
}

func (h *SupportHandler) Create(c *gin.Context) {
	var req struct {
		Subject string `json:"subject"`
		Message string `json:"message"`
	}
	_ = c.ShouldBindJSON(&req)
	subject, okS := clean(req.Subject, maxSubject)
	message, okM := clean(req.Message, maxMessage)
	if !okS || !okM {
		dto.BadRequest(c, errTicketText)
		return
	}
	t := entity.NewSupportTicket(middleware.MustUserID(c), subject, message)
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
	if err := h.repo.AttachMessages(c.Request.Context(), tickets); err != nil {
		dto.Internal(c, err)
		return
	}
	out := make([]gin.H, 0, len(tickets))
	for _, t := range tickets {
		out = append(out, ticketJSON(t))
	}
	dto.OK(c, out)
}

// POST /support/tickets/:id/messages — человек дописывает в своё обращение.
// Обращение снова становится «ждёт ответа», даже если было закрыто.
func (h *SupportHandler) Reply(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		dto.BadRequest(c, "invalid ticket id")
		return
	}
	var req struct {
		Message string `json:"message"`
	}
	_ = c.ShouldBindJSON(&req)
	message, ok := clean(req.Message, maxMessage)
	if !ok {
		dto.BadRequest(c, errMessageText)
		return
	}
	t, err := h.repo.GetByID(c.Request.Context(), id)
	// Чужое обращение для человека не существует: не подсказываем, что такой номер есть.
	if err != nil || t.UserID != middleware.MustUserID(c) {
		dto.NotFound(c)
		return
	}
	if _, err := h.repo.AddMessage(c.Request.Context(), id, false, message, entity.TicketOpen); err != nil {
		dto.Internal(c, err)
		return
	}
	h.respond(c, id)
}

// respond отдаёт обращение со всей перепиской.
func (h *SupportHandler) respond(c *gin.Context, id uuid.UUID) {
	t, err := h.repo.GetByID(c.Request.Context(), id)
	if err != nil {
		dto.NotFound(c)
		return
	}
	if err := h.repo.AttachMessages(c.Request.Context(), []*entity.SupportTicket{t}); err != nil {
		dto.Internal(c, err)
		return
	}
	dto.OK(c, ticketJSON(t))
}

func (h *SupportHandler) AdminList(c *gin.Context) {
	// Свой предел, а не общий на 100 строк: неотвеченное обращение не должно пропасть из панели.
	limit, _ := strconv.Atoi(c.Query("limit"))
	if limit <= 0 {
		limit = 300
	}
	if limit > 500 {
		limit = 500
	}
	page, _ := strconv.Atoi(c.Query("page"))
	if page < 1 {
		page = 1
	}
	tickets, err := h.repo.ListAll(c.Request.Context(), limit, (page-1)*limit)
	if err != nil {
		dto.Internal(c, err)
		return
	}
	if err := h.repo.AttachMessages(c.Request.Context(), tickets); err != nil {
		dto.Internal(c, err)
		return
	}

	// Автора подтягиваем одним запросом: без имени и телефона админу просто
	// некому отвечать, а по запросу на обращение список из сотни тикетов
	// сходил бы в базу сто раз.
	authors := map[uuid.UUID]*entity.User{}
	if h.users != nil && len(tickets) > 0 {
		ids := make([]uuid.UUID, 0, len(tickets))
		for _, t := range tickets {
			ids = append(ids, t.UserID)
		}
		if m, err := h.users.GetByIDs(c.Request.Context(), ids); err == nil {
			authors = m
		}
	}

	out := make([]gin.H, 0, len(tickets))
	for _, t := range tickets {
		item := ticketJSON(t)
		if u, ok := authors[t.UserID]; ok {
			item["author_name"] = u.FullName
			item["author_phone"] = u.Phone
			item["author_role"] = string(u.Role)
		}
		out = append(out, item)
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
	if req.Status != nil && !entity.ValidTicketStatus(*req.Status) {
		dto.BadRequest(c, "status must be open, in_progress or closed")
		return
	}
	t, err := h.repo.GetByID(c.Request.Context(), id)
	if err != nil {
		dto.NotFound(c)
		return
	}
	reply := ""
	if req.AdminReply != nil {
		reply, _ = clean(*req.AdminReply, maxMessage)
	}
	switch {
	case reply != "":
		// Ответ без явного статуса переводит обращение «в работу»: мяч на стороне человека.
		status := entity.TicketInProgress
		if req.Status != nil {
			status = *req.Status
		}
		if _, err := h.repo.AddMessage(c.Request.Context(), id, true, reply, status); err != nil {
			dto.Internal(c, err)
			return
		}
		if h.notify != nil {
			body := reply
			if utf8.RuneCountInString(body) > 140 {
				body = string([]rune(body)[:140]) + "…"
			}
			// Уведомление не должно задерживать ответ панели и рваться, когда запрос завершён.
			go h.notify.NotifyUser(context.Background(), t.UserID, "Ответ поддержки", body,
				map[string]string{"type": "support_reply", "ticket_id": id.String(), "open": "support"})
		}
	case req.Status != nil:
		if err := h.repo.SetStatus(c.Request.Context(), id, *req.Status); err != nil {
			dto.Internal(c, err)
			return
		}
	}
	h.respond(c, id)
}
