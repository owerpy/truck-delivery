// Package broadcast – рассылка водителям о новых грузах: по расписанию, один раз каждому.
package broadcast

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"

	"github.com/truck-delivery/platform/internal/domain/entity"
	"github.com/truck-delivery/platform/pkg/fcm"
	"github.com/truck-delivery/platform/pkg/geo"
)

const (
	fromHour, toHour = 9, 20                 // пишем только днём
	lateLimit        = 4 * time.Hour         // сервер лежал дольше – не шлём задним числом
	minLoads         = 10                    // "3 новых груза" – не повод звать водителя
	pause            = 60 * time.Millisecond // Telegram принимает не больше тридцати сообщений в секунду
	MaxText          = 300
)

// DefaultUz и DefaultRu – текст, с которого начинают. {города} подставится при отправке.
const (
	DefaultUz = "{города} va boshqa yo‘nalishlar. Yo‘lingizga mosini tanlang va egasiga qo‘ng‘iroq qiling."
	DefaultRu = "{города} и другие направления. Выберите груз по пути и позвоните хозяину."
)

type Store interface {
	Loads(ctx context.Context) (int, []string, error)
	Due(ctx context.Context, now time.Time) (*entity.Broadcast, error)
	Begin(ctx context.Context, id uuid.UUID, uz, ru string, loads int) (bool, error)
	Finish(ctx context.Context, id uuid.UUID, status string) error
	Next(ctx context.Context, id uuid.UUID) (*entity.BroadcastTarget, error)
	Mark(ctx context.Context, id uuid.UUID, t *entity.BroadcastTarget, status string) error
}

type Push interface {
	Enabled() bool
	Send(ctx context.Context, token, title, body string, data map[string]string) error
}

type Bot interface {
	Enabled() bool
	SendMessage(ctx context.Context, chatID int64, text string) error
	SendWebAppButton(ctx context.Context, chatID int64, text, button, open string) error
}

type Owners interface {
	OwnerChats(ctx context.Context) ([]int64, error)
}

type Service struct {
	store  Store
	push   Push
	bot    Bot
	owners Owners
	log    *zap.Logger
	now    func() time.Time
	pause  time.Duration
}

func New(store Store, push Push, bot Bot, owners Owners, log *zap.Logger) *Service {
	if log == nil {
		log = zap.NewNop()
	}
	return &Service{store: store, push: push, bot: bot, owners: owners, log: log, now: time.Now, pause: pause}
}

var Tashkent = func() *time.Location {
	if l, err := time.LoadLocation("Asia/Tashkent"); err == nil {
		return l
	}
	return time.FixedZone("UZT", 5*3600)
}()

// OpenHours – можно ли сейчас писать людям.
func OpenHours(t time.Time) bool {
	h := t.In(Tashkent).Hour()
	return h >= fromHour && h < toHour
}

func loadsRu(n int) string {
	switch {
	case n%10 == 1 && n%100 != 11:
		return fmt.Sprintf("%d новый груз", n)
	case n%10 >= 2 && n%10 <= 4 && (n%100 < 10 || n%100 >= 20):
		return fmt.Sprintf("%d новых груза", n)
	}
	return fmt.Sprintf("%d новых грузов", n)
}

// Fill подставляет города. Городов нет – фраза остаётся цельной.
func Fill(text, lang string, regions []string) string {
	names := make([]string, 0, len(regions))
	for _, r := range regions {
		if lang == "uz" {
			r = geo.RegionUz(r)
		}
		names = append(names, r)
	}
	list := strings.Join(names, ", ")
	if list == "" {
		list = map[string]string{"uz": "O‘zbekiston", "ru": "Узбекистан"}[lang]
	}
	return strings.ReplaceAll(text, "{города}", list)
}

// Title – заголовок уведомления, влезает в одну строку телефона.
func Title(n int) string { return strconv.Itoa(n) + " ta yangi yuk · " + loadsRu(n) }

// ChatText – сообщение бота.
func ChatText(n int, uz, ru string) string {
	return fmt.Sprintf("🚛 Bir kunda %d ta yangi yuk\n%s\n\n🚛 За сутки %s\n%s", n, uz, loadsRu(n), ru)
}

// Run – один проход: если пора, отправить всю рассылку.
func (s *Service) Run(ctx context.Context) error {
	now := s.now()
	b, err := s.store.Due(ctx, now)
	if err != nil || b == nil || !OpenHours(now) {
		return err
	}
	if b.Status == "scheduled" {
		if now.Sub(b.SendAt) > lateLimit {
			s.tell(ctx, "⚠️ Karvon: рассылка водителям не ушла вовремя, поэтому я её снял. Поставьте новую в админке.")
			return s.store.Finish(ctx, b.ID, "missed")
		}
		n, regions, err := s.store.Loads(ctx)
		if err != nil {
			return err
		}
		if n < minLoads {
			s.tell(ctx, fmt.Sprintf("⚠️ Karvon: рассылку водителям не отправил, за сутки всего %s.", loadsRu(n)))
			return s.store.Finish(ctx, b.ID, "missed")
		}
		b.TextUz, b.TextRu, b.Loads = Fill(b.TextUz, "uz", regions), Fill(b.TextRu, "ru", regions), n
		if ok, err := s.store.Begin(ctx, b.ID, b.TextUz, b.TextRu, n); err != nil || !ok {
			return err
		}
	}
	return s.sendAll(ctx, b)
}

func (s *Service) sendAll(ctx context.Context, b *entity.Broadcast) error {
	title, body := Title(b.Loads), b.TextUz+"\n"+b.TextRu
	chat := ChatText(b.Loads, b.TextUz, b.TextRu)
	count := map[string]int{}
	for {
		t, err := s.store.Next(ctx, b.ID)
		if err != nil {
			return err // продолжим со следующего адресата в следующий проход
		}
		if t == nil {
			break
		}
		status := s.one(ctx, t, title, body, chat)
		if err := s.store.Mark(ctx, b.ID, t, status); err != nil {
			s.log.Warn("рассылка: итог не записан", zap.Error(err))
		}
		if status == "sent" {
			count[t.Channel]++
		} else {
			count[status]++
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(s.pause):
		}
	}
	if err := s.store.Finish(ctx, b.ID, "done"); err != nil {
		return err
	}
	s.log.Info("рассылка водителям ушла", zap.Any("итог", count))
	s.tell(ctx, fmt.Sprintf("✅ Karvon: рассылка водителям ушла.\nНа телефон: %d\nВ бот: %d\nНе дошло: %d (приложение удалено или бот закрыт)",
		count["push"], count["tg"], count["gone"]+count["failed"]))
	return nil
}

func (s *Service) one(ctx context.Context, t *entity.BroadcastTarget, title, body, chat string) string {
	var err error
	switch {
	case t.Channel == "push" && t.Token != "" && s.push.Enabled():
		err = s.push.Send(ctx, t.Token, title, body, map[string]string{"type": "broadcast", "open": "board"})
		if errors.Is(err, fcm.ErrGone) {
			return "gone"
		}
	case t.Channel == "tg" && t.TelegramID != 0 && s.bot.Enabled():
		err = s.bot.SendWebAppButton(ctx, t.TelegramID, chat, "Yuklarni ochish · Открыть грузы", "board")
		if err != nil && strings.Contains(err.Error(), "status=403") {
			return "gone"
		}
	default:
		return "failed"
	}
	if err != nil {
		s.log.Warn("рассылка: не отправлено", zap.String("channel", t.Channel), zap.Error(err))
		return "failed"
	}
	return "sent"
}

func (s *Service) tell(ctx context.Context, text string) {
	chats, err := s.owners.OwnerChats(ctx)
	if err != nil {
		return
	}
	for _, id := range chats {
		_ = s.bot.SendMessage(ctx, id, text)
	}
}

// Start проверяет раз в tick (по умолчанию раз в 30 секунд). Проходы не пересекаются.
func (s *Service) Start(ctx context.Context, tick time.Duration) {
	if tick <= 0 {
		tick = 30 * time.Second
	}
	go func() {
		t := time.NewTicker(tick)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				if err := s.Run(ctx); err != nil {
					s.log.Warn("рассылка водителям", zap.Error(err))
				}
			}
		}
	}()
}
