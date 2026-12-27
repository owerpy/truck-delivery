package broadcast

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/truck-delivery/platform/internal/domain/entity"
	"github.com/truck-delivery/platform/pkg/fcm"
)

type fake struct {
	b      *entity.Broadcast
	loads  int
	queue  []*entity.BroadcastTarget
	marks  map[string]int
	pushes []string
	chats  []string
	owner  []string
	broken error // Next отказывает
}

func (f *fake) Loads(context.Context) (int, []string, error) {
	return f.loads, []string{"Ташкент", "Бухара", "Фергана"}, nil
}
func (f *fake) Due(_ context.Context, now time.Time) (*entity.Broadcast, error) {
	if f.b.Status == "sending" || f.b.Status == "scheduled" && !f.b.SendAt.After(now) {
		c := *f.b
		return &c, nil
	}
	return nil, nil
}
func (f *fake) Begin(_ context.Context, _ uuid.UUID, uz, ru string, n int) (bool, error) {
	f.b.Status, f.b.TextUz, f.b.TextRu, f.b.Loads = "sending", uz, ru, n
	return true, nil
}
func (f *fake) Finish(_ context.Context, _ uuid.UUID, st string) error { f.b.Status = st; return nil }
func (f *fake) Next(context.Context, uuid.UUID) (*entity.BroadcastTarget, error) {
	if f.broken != nil {
		return nil, f.broken
	}
	if len(f.queue) == 0 {
		return nil, nil
	}
	t := f.queue[0]
	f.queue = f.queue[1:]
	return t, nil
}
func (f *fake) Mark(_ context.Context, _ uuid.UUID, _ *entity.BroadcastTarget, st string) error {
	f.marks[st]++
	return nil
}
func (f *fake) Enabled() bool { return true }
func (f *fake) Send(_ context.Context, token, title, body string, data map[string]string) error {
	switch token {
	case "dead":
		return fcm.ErrGone
	case "err":
		return errors.New("нет связи")
	}
	f.pushes = append(f.pushes, title+"\n"+body+"\n"+data["open"])
	return nil
}
func (f *fake) SendMessage(_ context.Context, _ int64, s string) error {
	f.owner = append(f.owner, s)
	return nil
}
func (f *fake) SendWebAppButton(_ context.Context, id int64, text, _, open string) error {
	if id == 403 {
		return errors.New("telegram sendMessage: status=403 body=blocked")
	}
	f.chats = append(f.chats, text+"\n"+open)
	return nil
}
func (f *fake) OwnerChats(context.Context) ([]int64, error) { return []int64{1}, nil }

func start(at time.Time) (*fake, *Service) {
	f := &fake{loads: 68, marks: map[string]int{}, b: &entity.Broadcast{ID: uuid.New(), Status: "scheduled", TextUz: DefaultUz, TextRu: DefaultRu,
		SendAt: time.Date(2026, 12, 28, 10, 0, 0, 0, Tashkent)},
		queue: []*entity.BroadcastTarget{{Channel: "push", Token: "a"}, {Channel: "push", Token: "dead"}, {Channel: "push", Token: "err"},
			{Channel: "tg", TelegramID: 5}, {Channel: "tg", TelegramID: 403}}}
	s := New(f, f, f, f, nil)
	s.pause, s.now = 0, func() time.Time { return at }
	return f, s
}

func day(h, m int) time.Time { return time.Date(2026, 12, 28, h, m, 0, 0, Tashkent) }

func TestRun(t *testing.T) {
	ctx := context.Background()
	f, s := start(day(9, 59))
	if err := s.Run(ctx); err != nil || f.b.Status != "scheduled" || len(f.pushes) != 0 {
		t.Fatal("раньше времени не шлём")
	}
	s.now = func() time.Time { return day(10, 0) }
	if err := s.Run(ctx); err != nil || f.b.Status != "done" {
		t.Fatalf("%v %s", err, f.b.Status)
	}
	if len(f.pushes) != 1 || len(f.chats) != 1 || f.marks["sent"] != 2 || f.marks["gone"] != 2 || f.marks["failed"] != 1 {
		t.Fatalf("итоги: %+v", f)
	}
	want := "68 ta yangi yuk · 68 новых грузов\nToshkent, Buxoro, Farg‘ona va boshqa yo‘nalishlar. Yo‘lingizga mosini tanlang va egasiga qo‘ng‘iroq qiling.\n" +
		"Ташкент, Бухара, Фергана и другие направления. Выберите груз по пути и позвоните хозяину.\nboard"
	if f.pushes[0] != want {
		t.Fatalf("уведомление:\n%s", f.pushes[0])
	}
	if !strings.Contains(f.chats[0], "Bir kunda 68 ta yangi yuk") || !strings.Contains(f.chats[0], "За сутки 68 новых грузов") {
		t.Fatalf("бот: %s", f.chats[0])
	}
	if len(f.owner) != 1 || !strings.Contains(f.owner[0], "На телефон: 1\nВ бот: 1\nНе дошло: 3") {
		t.Fatalf("итог владельцу: %q", f.owner)
	}
	_ = s.Run(ctx)
	if len(f.pushes) != 1 || len(f.owner) != 1 {
		t.Fatal("второй раз не шлём")
	}
}

func TestRunRefuses(t *testing.T) {
	ctx := context.Background()
	f, s := start(day(14, 30))
	if _ = s.Run(ctx); f.b.Status != "missed" || len(f.pushes) != 0 || len(f.owner) != 1 {
		t.Fatalf("сервер лежал: задним числом не шлём: %+v", f)
	}
	f, s = start(day(10, 0))
	f.loads = 3
	if _ = s.Run(ctx); f.b.Status != "missed" || len(f.pushes) != 0 || !strings.Contains(f.owner[0], "3 новых груза") {
		t.Fatalf("мало грузов: %+v", f)
	}
	f, s = start(day(21, 0))
	f.b.Status = "sending"
	if _ = s.Run(ctx); len(f.pushes) != 0 || f.b.Status != "sending" {
		t.Fatal("прерванную рассылку ночью не продолжаем")
	}
	// обрыв посреди отправки: продолжаем с остатка, начатые не повторяем
	f, s = start(day(10, 0))
	f.broken = errors.New("база")
	if s.Run(ctx) == nil || f.b.Status != "sending" {
		t.Fatal("обрыв – рассылка ждёт продолжения")
	}
	f.broken = nil
	if err := s.Run(ctx); err != nil || f.b.Status != "done" || len(f.pushes) != 1 {
		t.Fatalf("продолжили: %v %+v", err, f)
	}
}

func TestWords(t *testing.T) {
	for n, want := range map[int]string{1: "1 новый груз", 11: "11 новых грузов", 21: "21 новый груз", 62: "62 новых груза", 113: "113 новых грузов"} {
		if got := loadsRu(n); got != want {
			t.Errorf("%d: %q", n, got)
		}
	}
	if s := Fill(DefaultRu, "ru", nil); strings.Contains(s, "{") {
		t.Error(s)
	}
}
