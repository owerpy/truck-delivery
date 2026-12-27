package watch

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

type fake struct {
	last   *time.Time
	warned bool
	chats  []int64
	sent   []string
	fail   bool
}

func (f *fake) LastAdAt(context.Context) (*time.Time, error) { return f.last, nil }
func (f *fake) AdsSilent(context.Context) (bool, error)      { return f.warned, nil }
func (f *fake) SetAdsSilent(_ context.Context, v bool) error { f.warned = v; return nil }
func (f *fake) OwnerChats(context.Context) ([]int64, error)  { return f.chats, nil }
func (f *fake) SendMessage(_ context.Context, _ int64, t string) error {
	if f.fail {
		return errors.New("нет связи")
	}
	f.sent = append(f.sent, t)
	return nil
}

func TestCheckAds(t *testing.T) {
	ctx := context.Background()
	day := time.Date(2026, 12, 27, 15, 0, 0, 0, tashkent)
	at := func(ago time.Duration) *time.Time { v := day.Add(-ago); return &v }
	f := &fake{last: at(5 * time.Hour), chats: []int64{1}}
	_ = CheckAds(ctx, f, f, day)
	if len(f.sent) != 0 {
		t.Fatal("пять часов – обычный перерыв")
	}
	f.last = at(7 * time.Hour)
	_ = CheckAds(ctx, f, f, time.Date(2026, 12, 27, 23, 0, 0, 0, tashkent))
	if len(f.sent) != 0 {
		t.Fatal("ночью не тревожим")
	}
	f.fail = true
	if CheckAds(ctx, f, f, day) == nil || f.warned {
		t.Fatal("не отправилось – надо повторить")
	}
	f.fail = false
	for i := 0; i < 3; i++ {
		_ = CheckAds(ctx, f, f, day)
	}
	if len(f.sent) != 1 || !strings.Contains(f.sent[0], "27.12 в 08:00") {
		t.Fatalf("предупреждаем один раз: %q", f.sent)
	}
	f.last = at(time.Minute)
	for i := 0; i < 3; i++ {
		_ = CheckAds(ctx, f, f, day)
	}
	if len(f.sent) != 2 || !strings.Contains(f.sent[1], "снова") {
		t.Fatalf("и один раз сообщаем, что пошли: %q", f.sent)
	}
	f.last, f.chats = nil, nil
	_ = CheckAds(ctx, f, f, day)
	if f.warned {
		t.Fatal("писать некому – отметку не ставим")
	}
}
