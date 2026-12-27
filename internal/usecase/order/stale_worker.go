package order

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"

	"github.com/truck-delivery/platform/internal/domain/entity"
	"github.com/truck-delivery/platform/pkg/geo"
	"github.com/truck-delivery/platform/pkg/tgbot"
)

// Старые заявки и рейсы. Заявку без водителя дольше срока из правила сначала
// спрашиваем: "Ещё актуальна?" – и закрываем, только если за сутки не ответили.
// Рейс в пути, где неделю ничего не происходит, сами не закрываем – спрашиваем водителя.

// StaleSource — правило, списки и журнал, куда пишется каждое закрытие.
type StaleSource interface {
	StaleRule(ctx context.Context) (int, error)
	StaleToAsk(ctx context.Context, days int, now time.Time) ([]uuid.UUID, error)
	StaleToClose(ctx context.Context, days int, now time.Time) ([]uuid.UUID, error)
	TripsToAsk(ctx context.Context, quiet time.Duration, now time.Time) ([]uuid.UUID, error)
	MarkAsked(ctx context.Context, id uuid.UUID, now time.Time) error
	StillNeeded(ctx context.Context, id uuid.UUID, statuses ...string) (bool, error)
	AuditAdd(ctx context.Context, actorID uuid.UUID, action, targetID string, details map[string]any) error
}

// Asker — уведомления и вопросы с кнопками (notification.UseCase).
type Asker interface {
	Notifier
	AskUser(ctx context.Context, userID uuid.UUID, title, body string, data map[string]string, tgText string, choices []tgbot.Choice)
}

// People — кто есть кто: водитель по профилю и пользователь по Telegram.
type People interface {
	UserByTelegram(ctx context.Context, telegramID int64, role entity.Role) (*entity.User, error)
	DriverUser(ctx context.Context, profileID uuid.UUID) (uuid.UUID, bool)
}

const (
	// tripQuiet – сколько рейс может быть "в пути" без единого изменения.
	tripQuiet = 7 * 24 * time.Hour
	// Спрашиваем и закрываем днём: ночное сообщение от бота никому не нужно.
	askFromHour, askToHour = 9, 20
)

var tashkentTZ = func() *time.Location {
	if l, err := time.LoadLocation("Asia/Tashkent"); err == nil {
		return l
	}
	return time.FixedZone("UZT", 5*3600)
}()

// Stale — проверка старых заявок и ответы на вопросы о них.
type Stale struct {
	uc     UseCase
	src    StaleSource
	n      Asker
	people People
	log    *zap.Logger
	now    func() time.Time
}

func NewStale(uc UseCase, src StaleSource, n Asker, people People, log *zap.Logger) *Stale {
	if log == nil {
		log = zap.NewNop()
	}
	return &Stale{uc: uc, src: src, n: n, people: people, log: log, now: time.Now}
}

func daysWord(n int) string {
	if n%10 >= 2 && n%10 <= 4 && (n%100 < 10 || n%100 >= 20) {
		return strconv.Itoa(n) + " дня"
	}
	if n%10 == 1 && n%100 != 11 {
		return strconv.Itoa(n) + " день"
	}
	return strconv.Itoa(n) + " дней"
}

// orderLine – "Ташкент – Андижан, 5 т · KTB51M".
func orderLine(o *entity.Order, lang string) string {
	from, to, unit := o.FromRegion, o.ToRegion, "т"
	if lang == "uz" {
		from, to, unit = geo.RegionUz(from), geo.RegionUz(to), "t"
	}
	s := from + " – " + to
	if o.WeightKg > 0 {
		w := strings.TrimSuffix(strconv.FormatFloat(o.WeightKg/1000, 'f', 1, 64), ".0")
		s += ", " + strings.Replace(w, ".", ",", 1) + " " + unit
	}
	if o.OrderNumber != "" {
		s += " · " + o.OrderNumber
	}
	return s
}

// askOrder – вопрос заказчику на двух языках: какой язык ему ближе, бот не знает.
func askOrder(o *entity.Order) (string, []tgbot.Choice) {
	date := o.CreatedAt.In(tashkentTZ).Format("02.01")
	text := "📦 Yuk hali ham kerakmi?\n" + orderLine(o, "uz") + "\nAriza " + date + " dan beri haydovchi kutmoqda. Javob bo‘lmasa, bir sutkadan keyin yopamiz." +
		"\n\n📦 Заявка ещё актуальна?\n" + orderLine(o, "ru") + "\nЖдёт водителя с " + date + ". Если не ответите, через сутки закроем её."
	return text, []tgbot.Choice{
		{Text: "✅ Ha, kerak · Да, нужна", Data: "st:y:" + o.ID.String()},
		{Text: "Yo‘q, yoping · Нет, закройте", Data: "st:n:" + o.ID.String()},
	}
}

func askTrip(o *entity.Order) (string, []tgbot.Choice) {
	text := "🚛 Yuk yetkazildimi?\n" + orderLine(o, "uz") + "\nReys bir haftadan beri \"yo‘lda\" turibdi." +
		"\n\n🚛 Груз уже доставлен?\n" + orderLine(o, "ru") + "\nРейс больше недели стоит \"в пути\"."
	return text, []tgbot.Choice{
		{Text: "✅ Ha, yetkazildi · Да, доставлен", Data: "tr:d:" + o.ID.String()},
		{Text: "Hali yo‘ldaman · Ещё в пути", Data: "tr:w:" + o.ID.String()},
	}
}

// Run — один проход. Правило выключено (0 дней) — заявки не трогаем, про рейсы спрашиваем всё равно.
func (s *Stale) Run(ctx context.Context) (asked, closed int) {
	now := s.now()
	if h := now.In(tashkentTZ).Hour(); h < askFromHour || h >= askToHour {
		return 0, 0
	}
	list := func(what string, ids []uuid.UUID, err error) []uuid.UUID {
		if err != nil {
			s.log.Warn(what+": не удалось получить список", zap.Error(err))
		}
		return ids
	}
	days, err := s.src.StaleRule(ctx)
	if err == nil && days > 0 {
		// Сначала закрываем: заявка, о которой спросили сейчас, в этот проход не попадёт.
		ids, err := s.src.StaleToClose(ctx, days, now)
		for _, id := range list("старые заявки к закрытию", ids, err) {
			if s.close(ctx, id, days) {
				closed++
			}
		}
		ids, err = s.src.StaleToAsk(ctx, days, now)
		for _, id := range list("старые заявки", ids, err) {
			o, err := s.uc.GetByID(ctx, id, uuid.Nil, entity.RoleAdmin)
			// Отметку ставим до отправки: лучше не спросить, чем спрашивать каждый час.
			if err != nil || o == nil || s.src.MarkAsked(ctx, id, now) != nil {
				continue
			}
			text, choices := askOrder(o)
			s.n.AskUser(ctx, o.CustomerID, "Заявка ещё актуальна?",
				orderLine(o, "ru")+". Откройте заявку и ответьте. Без ответа через сутки закроем её.",
				map[string]string{"order_id": id.String(), "type": "order_still", "open": "order:" + id.String()}, text, choices)
			asked++
		}
	}
	ids, err := s.src.TripsToAsk(ctx, tripQuiet, now)
	for _, id := range list("рейсы без движения", ids, err) {
		o, err := s.uc.GetByID(ctx, id, uuid.Nil, entity.RoleAdmin)
		if err != nil || o == nil || o.AssignedDriverID == nil {
			continue
		}
		driver, ok := s.people.DriverUser(ctx, *o.AssignedDriverID)
		if !ok || s.src.MarkAsked(ctx, id, now) != nil {
			continue
		}
		text, choices := askTrip(o)
		s.n.AskUser(ctx, driver, "Груз уже доставлен?",
			orderLine(o, "ru")+". Если да, откройте рейс и отметьте доставку.",
			map[string]string{"order_id": id.String(), "type": "trip_still", "open": "order:" + id.String()}, text, choices)
		asked++
	}
	return asked, closed
}

func (s *Stale) close(ctx context.Context, id uuid.UUID, days int) bool {
	o, _ := s.uc.GetByID(ctx, id, uuid.Nil, entity.RoleAdmin)
	if err := s.uc.Cancel(ctx, id, uuid.Nil, entity.RoleAdmin); err != nil {
		s.log.Warn("старая заявка не закрыта", zap.String("order", id.String()), zap.Error(err))
		return false
	}
	_ = s.src.AuditAdd(ctx, uuid.Nil, "AUTO stale-cancel", id.String(), map[string]any{"days": days})
	if o != nil {
		s.n.NotifyUser(ctx, o.CustomerID, "Заявка закрыта",
			orderLine(o, "ru")+". Водитель не нашёлся за "+daysWord(days)+", и вы не ответили, нужна ли она. Если груз ещё нужно везти, создайте её заново.",
			map[string]string{"order_id": id.String(), "type": "order_stale_cancelled", "open": "order:" + id.String()})
	}
	return true
}

// Answer — нажали кнопку под вопросом. Возвращает, что написать вместо кнопок;
// пусто – не получилось, пусть попробует ещё раз.
func (s *Stale) Answer(ctx context.Context, telegramID int64, data string) string {
	const foreign = "Bu savol sizga emas · Этот вопрос не вам"
	p := strings.Split(data, ":")
	if len(p) != 3 {
		return foreign
	}
	id, err := uuid.Parse(p[2])
	if err != nil {
		return foreign
	}
	role := entity.RoleCustomer
	if p[0] == "tr" {
		role = entity.RoleDriver
	}
	user, err := s.people.UserByTelegram(ctx, telegramID, role)
	if err != nil || user == nil {
		return foreign
	}
	o, err := s.uc.GetByID(ctx, id, uuid.Nil, entity.RoleAdmin)
	if err != nil || o == nil {
		return ""
	}
	fail := func(err error) string {
		s.log.Warn("ответ на вопрос о заявке", zap.String("data", data), zap.Error(err))
		return ""
	}
	switch p[0] + p[1] {
	case "sty", "stn":
		if o.CustomerID != user.ID {
			return foreign
		}
		switch {
		case o.Status == entity.OrderStatusCancelled:
			return "Ariza allaqachon yopilgan · Заявка уже закрыта"
		case o.Status == entity.OrderStatusCompleted:
			return "Yuk yetkazib bo‘lingan · Груз уже доставлен"
		case o.Status != entity.OrderStatusSearching && o.Status != entity.OrderStatusCreated:
			return "Haydovchi topildi · Водитель уже нашёлся, откройте заявку в приложении"
		}
		if p[1] == "n" {
			if err := s.uc.Cancel(ctx, id, user.ID, entity.RoleCustomer); err != nil {
				return fail(err)
			}
			return "Ariza yopildi · Заявка закрыта"
		}
		if err := s.Keep(ctx, id, user.ID); err != nil {
			return fail(err)
		}
		return "✅ Haydovchi qidiryapmiz · Ищем водителя дальше"
	case "trd", "trw":
		if driver, ok := s.driverOf(ctx, o); !ok || driver != user.ID {
			return foreign
		}
		if o.Status == entity.OrderStatusCompleted {
			return "✅ Reys yakunlangan · Рейс уже завершён"
		}
		if o.Status != entity.OrderStatusInProgress {
			return "Reys holati o‘zgargan · Рейс уже в другом статусе, откройте его в приложении"
		}
		if p[1] == "w" {
			if ok, err := s.src.StillNeeded(ctx, id, string(entity.OrderStatusInProgress)); err != nil || !ok {
				return fail(err)
			}
			return "Yaxshi yo‘l! · Хорошей дороги! Когда довезёте, отметьте доставку в приложении"
		}
		if err := s.uc.CompleteDelivery(ctx, id, user.ID); err != nil {
			return fail(err)
		}
		s.n.NotifyUser(ctx, o.CustomerID, "Груз доставлен ✅", "Ваш груз успешно доставлен",
			map[string]string{"order_id": id.String(), "type": "completed"})
		return "✅ Reys yakunlandi · Рейс завершён"
	}
	return foreign
}

// Keep — заказчик подтвердил, что заявка нужна: ищем водителя дальше.
func (s *Stale) Keep(ctx context.Context, id, customerID uuid.UUID) error {
	o, err := s.uc.GetByID(ctx, id, customerID, entity.RoleCustomer)
	if err != nil {
		return err
	}
	ok, err := s.src.StillNeeded(ctx, o.ID, string(entity.OrderStatusSearching), string(entity.OrderStatusCreated))
	if err == nil && !ok {
		return &entity.InvalidTransitionError{From: o.Status, To: entity.OrderStatusSearching}
	}
	return err
}

func (s *Stale) driverOf(ctx context.Context, o *entity.Order) (uuid.UUID, bool) {
	if o.AssignedDriverID == nil {
		return uuid.Nil, false
	}
	return s.people.DriverUser(ctx, *o.AssignedDriverID)
}

// Start — проверка раз в tick (по умолчанию раз в час).
func (s *Stale) Start(ctx context.Context, tick time.Duration) {
	if tick <= 0 {
		tick = time.Hour
	}
	go func() {
		t := time.NewTicker(tick)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				if a, c := s.Run(ctx); a+c > 0 {
					s.log.Info("старые заявки", zap.Int("спросили", a), zap.Int("закрыли", c))
				}
			}
		}
	}()
}
