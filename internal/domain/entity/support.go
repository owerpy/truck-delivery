package entity

import (
	"time"

	"github.com/google/uuid"
)

type SupportTicket struct {
	ID         uuid.UUID
	UserID     uuid.UUID
	Subject    string
	Message    string
	Status     string
	AdminReply *string
	CreatedAt  time.Time
	UpdatedAt  time.Time
	// Messages — переписка после первого сообщения: ответы поддержки и дополнения автора.
	Messages []SupportMessage
}

// SupportMessage — одно сообщение в обращении.
type SupportMessage struct {
	ID        uuid.UUID
	TicketID  uuid.UUID
	FromAdmin bool
	Body      string
	CreatedAt time.Time
}

// Статусы обращения: open — ждёт ответа поддержки, in_progress — поддержка ответила, closed — закрыто.
const (
	TicketOpen       = "open"
	TicketInProgress = "in_progress"
	TicketClosed     = "closed"
)

// ValidTicketStatus — других статусов у обращения нет.
func ValidTicketStatus(s string) bool {
	return s == TicketOpen || s == TicketInProgress || s == TicketClosed
}

func NewSupportTicket(userID uuid.UUID, subject, message string) *SupportTicket {
	now := time.Now()
	return &SupportTicket{
		ID:        uuid.New(),
		UserID:    userID,
		Subject:   subject,
		Message:   message,
		Status:    "open",
		CreatedAt: now,
		UpdatedAt: now,
	}
}
