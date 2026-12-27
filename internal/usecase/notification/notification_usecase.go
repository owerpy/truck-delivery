package notification

import (
	"context"
	"strings"

	"github.com/google/uuid"
	"github.com/truck-delivery/platform/internal/domain/repository"
	"github.com/truck-delivery/platform/pkg/fcm"
	"github.com/truck-delivery/platform/pkg/tgbot"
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
	store    Store
}

// Store — лента уведомлений в приложении (колокольчик).
type Store interface {
	Add(ctx context.Context, userID uuid.UUID, title, body, open string) error
}

// SetStore включает запись уведомлений в ленту.
func (uc *UseCase) SetStore(s Store) { uc.store = s }

func New(userRepo repository.UserRepository, sender *fcm.Sender,
	tgRepo repository.TelegramRepository, tg TgSender) *UseCase {
	return &UseCase{userRepo: userRepo, fcm: sender, tgRepo: tgRepo, tg: tg}
}

func (uc *UseCase) NotifyUser(ctx context.Context, userID uuid.UUID, title, body string, data map[string]string) {
	user, err := uc.userRepo.GetByID(ctx, userID)
	if err != nil {
		return
	}
	// Сначала в ленту: даже без пуша и Telegram человек увидит уведомление под колокольчиком.
	if uc.store != nil {
		_ = uc.store.Add(ctx, userID, title, body, data["open"])
	}
	if user.FCMToken != "" {
		uc.fcm.Send(ctx, user.FCMToken, title, body, data)
	}
	// Дублируем в Telegram, если аккаунт привязан к боту (Mini App).
	// Если в уведомлении есть «куда открыть» — добавляем кнопку, которая сразу
	// открывает мини-апп на нужном экране (заявка, обратный груз, главная).
	if uc.tg != nil && uc.tg.Enabled() && uc.tgRepo != nil {
		if tgID, ok := uc.tgRepo.GetTelegramIDByUserID(ctx, userID); ok {
			text := title + "\n" + body
			if bs, can := uc.tg.(tgButtonSender); can && data["open"] != "" {
				_ = bs.SendWebAppButton(ctx, tgID, text, ButtonText(data["open"]), data["open"])
			} else {
				_ = uc.tg.SendMessage(ctx, tgID, text)
			}
		}
	}
}

// AskUser — вопрос, на который отвечают кнопками прямо в чате с ботом. В ленту и пуш
// идёт обычное уведомление: из него человек попадёт на экран, где может ответить.
func (uc *UseCase) AskUser(ctx context.Context, userID uuid.UUID, title, body string, data map[string]string,
	tgText string, choices []tgbot.Choice) {
	user, err := uc.userRepo.GetByID(ctx, userID)
	if err != nil {
		return
	}
	if uc.store != nil {
		_ = uc.store.Add(ctx, userID, title, body, data["open"])
	}
	if user.FCMToken != "" {
		uc.fcm.Send(ctx, user.FCMToken, title, body, data)
	}
	if cs, can := uc.tg.(tgChoiceSender); can && uc.tg.Enabled() && uc.tgRepo != nil {
		if tgID, ok := uc.tgRepo.GetTelegramIDByUserID(ctx, userID); ok {
			_ = cs.SendChoices(ctx, tgID, tgText, choices)
		}
	}
}

type tgChoiceSender interface {
	SendChoices(ctx context.Context, chatID int64, text string, choices []tgbot.Choice) error
}

// tgButtonSender — бот умеет слать сообщение с кнопкой мини-аппа.
type tgButtonSender interface {
	SendWebAppButton(ctx context.Context, chatID int64, text, button, open string) error
}

// ButtonText — подпись кнопки под сообщением бота.
func ButtonText(open string) string {
	switch {
	case strings.HasPrefix(open, "order:"):
		return "🚛 Открыть заявку"
	case strings.HasPrefix(open, "return:"):
		return "↩️ Смотреть обратный груз"
	case strings.HasPrefix(open, "ad:"):
		return "📦 Открыть груз"
	case open == "board":
		return "📋 Открыть доску"
	case open == "documents":
		return "📄 Мои документы"
	case open == "support":
		return "💬 Открыть ответ"
	default:
		return "🚛 Открыть приложение"
	}
}
