package order

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/truck-delivery/platform/internal/domain/entity"
	domainerrors "github.com/truck-delivery/platform/internal/domain/errors"
	"github.com/truck-delivery/platform/pkg/tgbot"
)

// world – заявка, её люди и всё, что о ней спросили и сделали.
type world struct {
	UseCase
	o              *entity.Order
	driver         uuid.UUID
	days           int
	ask, close     bool
	trip           bool
	marked         int
	kept           int
	audit          []string
	asked, notices []string
	choices        []tgbot.Choice
	fail           bool
}

const (
	custTG, driverTG, otherTG = 1, 2, 3
)

func (w *world) GetByID(_ context.Context, id, who uuid.UUID, role entity.Role) (*entity.Order, error) {
	if id != w.o.ID {
		return nil, domainerrors.ErrNotFound
	}
	if role == entity.RoleCustomer && who != w.o.CustomerID {
		return nil, domainerrors.ErrForbidden
	}
	c := *w.o
	return &c, nil
}
func (w *world) Cancel(_ context.Context, _, _ uuid.UUID, _ entity.Role) error {
	if w.fail {
		return errors.New("база лежит")
	}
	w.o.Status = entity.OrderStatusCancelled
	return nil
}
func (w *world) CompleteDelivery(_ context.Context, _, _ uuid.UUID) error {
	w.o.Status = entity.OrderStatusCompleted
	return nil
}
func (w *world) StaleRule(context.Context) (int, error) { return w.days, nil }
func (w *world) one(v bool) ([]uuid.UUID, error) {
	if v {
		return []uuid.UUID{w.o.ID}, nil
	}
	return nil, nil
}
func (w *world) StaleToAsk(context.Context, int, time.Time) ([]uuid.UUID, error) { return w.one(w.ask) }
func (w *world) StaleToClose(context.Context, int, time.Time) ([]uuid.UUID, error) {
	return w.one(w.close)
}
func (w *world) TripsToAsk(context.Context, time.Duration, time.Time) ([]uuid.UUID, error) {
	return w.one(w.trip)
}
func (w *world) MarkAsked(context.Context, uuid.UUID, time.Time) error { w.marked++; return nil }
func (w *world) StillNeeded(_ context.Context, _ uuid.UUID, st ...string) (bool, error) {
	for _, s := range st {
		if s == string(w.o.Status) {
			w.kept++
			return true, nil
		}
	}
	return false, nil
}
func (w *world) AuditAdd(_ context.Context, _ uuid.UUID, a, _ string, _ map[string]any) error {
	w.audit = append(w.audit, a)
	return nil
}
func (w *world) NotifyUser(_ context.Context, _ uuid.UUID, title, body string, _ map[string]string) {
	w.notices = append(w.notices, title+"\n"+body)
}
func (w *world) AskUser(_ context.Context, _ uuid.UUID, _, _ string, _ map[string]string, text string, c []tgbot.Choice) {
	w.asked, w.choices = append(w.asked, text), c
}
func (w *world) UserByTelegram(_ context.Context, tg int64, role entity.Role) (*entity.User, error) {
	switch {
	case tg == custTG && role == entity.RoleCustomer:
		return &entity.User{ID: w.o.CustomerID}, nil
	case tg == driverTG && role == entity.RoleDriver:
		return &entity.User{ID: w.driver}, nil
	case tg == otherTG:
		return &entity.User{ID: uuid.New()}, nil
	}
	return nil, domainerrors.ErrNotFound
}
func (w *world) DriverUser(context.Context, uuid.UUID) (uuid.UUID, bool) { return w.driver, true }

func newWorld(st entity.OrderStatus) (*world, *Stale) {
	p := uuid.New()
	w := &world{days: 14, driver: uuid.New(), o: &entity.Order{ID: uuid.New(), CustomerID: uuid.New(), OrderNumber: "KTB51M",
		FromRegion: "Ташкент", ToRegion: "Андижан", WeightKg: 4500, Status: st, AssignedDriverID: &p,
		CreatedAt: time.Date(2026, 7, 30, 10, 0, 0, 0, tashkentTZ)}}
	s := NewStale(w, w, w, w, nil)
	s.now = func() time.Time { return time.Date(2026, 12, 27, 12, 0, 0, 0, tashkentTZ) }
	return w, s
}

func TestStaleAsksThenCloses(t *testing.T) {
	ctx := context.Background()
	w, s := newWorld(entity.OrderStatusSearching)
	w.ask = true
	if a, c := s.Run(ctx); a != 1 || c != 0 || w.marked != 1 || w.o.Status != entity.OrderStatusSearching {
		t.Fatalf("сначала спрашиваем: %d %d %+v", a, c, w)
	}
	for _, want := range []string{"Toshkent – Andijon, 4,5 t", "Ташкент – Андижан, 4,5 т", "KTB51M", "30.07", "Yuk hali ham kerakmi?", "Заявка ещё актуальна?"} {
		if !strings.Contains(w.asked[0], want) {
			t.Errorf("в вопросе нет %q:\n%s", want, w.asked[0])
		}
	}
	for _, c := range w.choices {
		if len(c.Data) > 64 {
			t.Errorf("Telegram не примет кнопку длиннее 64 байт: %d", len(c.Data))
		}
	}
	w.ask, w.close = false, true
	if a, c := s.Run(ctx); a != 0 || c != 1 || w.o.Status != entity.OrderStatusCancelled || len(w.audit) != 1 ||
		!strings.Contains(w.notices[0], "за 14 дней") {
		t.Fatalf("без ответа закрываем: %d %d %+v", a, c, w)
	}

	// ночью и при выключенном правиле молчим
	w, s = newWorld(entity.OrderStatusSearching)
	w.ask, w.close, w.trip = true, true, true
	s.now = func() time.Time { return time.Date(2026, 12, 27, 3, 0, 0, 0, tashkentTZ) }
	if a, c := s.Run(ctx); a+c != 0 {
		t.Error("ночью не пишем")
	}
	w, s = newWorld(entity.OrderStatusSearching)
	w.ask, w.close, w.days = true, true, 0
	if a, c := s.Run(ctx); a+c != 0 || w.o.Status != entity.OrderStatusSearching {
		t.Error("правило выключено")
	}
}

func TestStaleAnswer(t *testing.T) {
	ctx := context.Background()
	w, s := newWorld(entity.OrderStatusSearching)
	id := w.o.ID.String()
	for _, tg := range []int64{driverTG, otherTG, 99} {
		if r := s.Answer(ctx, tg, "st:n:"+id); !strings.Contains(r, "не вам") || w.o.Status != entity.OrderStatusSearching {
			t.Fatalf("чужой закрыл заявку: %d %q", tg, r)
		}
	}
	for _, bad := range []string{"", "st", "st:n", "st:n:x", "st:n:" + id + ":1", "zz:y:" + id} {
		if s.Answer(ctx, custTG, bad); w.o.Status != entity.OrderStatusSearching || w.kept != 0 {
			t.Fatalf("испорченная кнопка сработала: %q", bad)
		}
	}
	if r := s.Answer(ctx, custTG, "st:y:"+id); w.kept != 1 || !strings.Contains(r, "дальше") {
		t.Fatalf("нужна: %q", r)
	}
	w.fail = true
	if r := s.Answer(ctx, custTG, "st:n:"+id); r != "" {
		t.Fatalf("не получилось – кнопки остаются: %q", r)
	}
	w.fail = false
	if r := s.Answer(ctx, custTG, "st:n:"+id); w.o.Status != entity.OrderStatusCancelled || !strings.Contains(r, "закрыта") {
		t.Fatalf("закрыть: %q", r)
	}
	if r := s.Answer(ctx, custTG, "st:y:"+id); w.kept != 1 || !strings.Contains(r, "уже закрыта") {
		t.Fatalf("закрытую не оживить: %q", r)
	}
	w, s = newWorld(entity.OrderStatusDriverPicked)
	if r := s.Answer(ctx, custTG, "st:n:"+w.o.ID.String()); w.o.Status != entity.OrderStatusDriverPicked || !strings.Contains(r, "нашёлся") {
		t.Fatalf("водитель успел взять – не отменяем: %q", r)
	}
}

func TestQuietTrip(t *testing.T) {
	ctx := context.Background()
	w, s := newWorld(entity.OrderStatusInProgress)
	w.trip, w.days = true, 0
	if a, c := s.Run(ctx); a != 1 || c != 0 || w.o.Status != entity.OrderStatusInProgress || !strings.Contains(w.asked[0], "Груз уже доставлен?") {
		t.Fatalf("о рейсе спрашиваем, сами не закрываем: %d %d %q", a, c, w.asked)
	}
	id := w.o.ID.String()
	if s.Answer(ctx, custTG, "tr:d:"+id); w.o.Status != entity.OrderStatusInProgress {
		t.Fatal("заказчик не может отметить доставку")
	}
	if r := s.Answer(ctx, driverTG, "tr:w:"+id); w.kept != 1 || !strings.Contains(r, "Хорошей дороги") {
		t.Fatalf("ещё в пути: %q", r)
	}
	if r := s.Answer(ctx, driverTG, "tr:d:"+id); w.o.Status != entity.OrderStatusCompleted || !strings.Contains(r, "завершён") || len(w.notices) != 1 {
		t.Fatalf("доставлен: %q %q", r, w.notices)
	}
	if r := s.Answer(ctx, driverTG, "tr:d:"+id); !strings.Contains(r, "уже завершён") || len(w.notices) != 1 {
		t.Fatalf("второе нажатие: %q", r)
	}
}
