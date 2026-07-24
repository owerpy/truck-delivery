package notification

import (
	"context"

	"github.com/google/uuid"
	"github.com/truck-delivery/platform/internal/domain/repository"
	"github.com/truck-delivery/platform/pkg/fcm"
)

// TgSender — отправка сообщений в Telegram (реализует pkg/tgbot.Bot).
type TgSender interface {
	SendMessage(ctx context.Context, chatID int64, text string) error
	Enabled() bool
}

type UseCase struct {
	userRepo repository.UserRepository
	fcm      *fcm.Sender
	tgRepo   repository.TelegramRepository
	tg       TgSender
}

func New(userRepo repository.UserRepository, sender *fcm.Sender,
	tgRepo repository.TelegramRepository, tg TgSender) *UseCase {
	return &UseCase{userRepo: userRepo, fcm: sender, tgRepo: tgRepo, tg: tg}
}

func (uc *UseCase) NotifyUser(ctx context.Context, userID uuid.UUID, title, body string, data map[string]string) {
	user, err := uc.userRepo.GetByID(ctx, userID)
	if err != nil {
		return
	}
	if user.FCMToken != "" {
		uc.fcm.Send(ctx, user.FCMToken, title, body, data)
	}
	// Дублируем в Telegram, если аккаунт привязан к боту (Mini App).
	if uc.tg != nil && uc.tg.Enabled() && uc.tgRepo != nil {
		if tgID, ok := uc.tgRepo.GetTelegramIDByUserID(ctx, userID); ok {
			_ = uc.tg.SendMessage(ctx, tgID, title+"\n"+body)
		}
	}
}
