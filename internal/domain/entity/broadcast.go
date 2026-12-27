package entity

import (
	"time"

	"github.com/google/uuid"
)

// Broadcast – рассылка водителям о новых грузах.
type Broadcast struct {
	ID         uuid.UUID  `json:"id"`
	TextUz     string     `json:"text_uz"`
	TextRu     string     `json:"text_ru"`
	SendAt     time.Time  `json:"send_at"`
	Status     string     `json:"status"`
	Loads      int        `json:"loads"`
	StartedAt  *time.Time `json:"started_at"`
	FinishedAt *time.Time `json:"finished_at"`
	// Итог: сколько ушло на телефон и в бот, сколько не дошло, сколько водителей потом зашли.
	Push     int `json:"push"`
	Telegram int `json:"telegram"`
	Gone     int `json:"gone"`
	Failed   int `json:"failed"`
	Returned int `json:"returned"`
}

// BroadcastTarget – один адресат.
type BroadcastTarget struct {
	UserID     uuid.UUID
	Channel    string // push | tg
	Token      string
	TelegramID int64
}
