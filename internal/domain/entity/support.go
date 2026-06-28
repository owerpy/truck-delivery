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
