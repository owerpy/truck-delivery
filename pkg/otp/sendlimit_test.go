package otp

import (
	"testing"
	"time"
)

func newTestSendLimiter(cooldown time.Duration, perHour, perDay, global int) (*SendLimiter, *time.Time) {
	l := NewSendLimiter(cooldown, perHour, perDay, global)
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	l.now = func() time.Time { return now }
	return l, &now
}

func TestSendLimiterCooldown(t *testing.T) {
	l, now := newTestSendLimiter(time.Minute, 0, 0, 0)
	if w, r := l.Allow("+998 90 111 22 33", false); w != 0 || r != "" {
		t.Fatalf("первый запрос должен пройти: %v %s", w, r)
	}
	// тот же номер в другом написании — тот же человек, повтор в Telegram ждёт
	w, r := l.Allow("998901112233", false)
	if r != LimitCooldown || w != time.Minute {
		t.Fatalf("повтор сразу: ждём минуту, получили %v %s", w, r)
	}
	// Telegram под рукой нет — SMS можно сразу, у канала своя пауза
	if _, r := l.Allow("998901112233", true); r != "" {
		t.Fatalf("SMS после Telegram должно пройти сразу: %s", r)
	}
	if _, r := l.Allow("998901112233", true); r != LimitCooldown {
		t.Fatalf("второе SMS сразу: ждали паузу, получили %q", r)
	}
	*now = now.Add(61 * time.Second)
	if _, r := l.Allow("998901112233", true); r != "" {
		t.Fatalf("после паузы должен пройти, причина %s", r)
	}
	if _, r := l.Allow("998901112244", false); r != "" {
		t.Fatalf("другой номер паузой не связан: %s", r)
	}
}

func TestSendLimiterSMSPerPhone(t *testing.T) {
	l, now := newTestSendLimiter(0, 2, 3, 0)
	p := "998901112233"
	for i := 0; i < 2; i++ {
		if _, r := l.Allow(p, true); r != "" {
			t.Fatalf("SMS %d должно пройти: %s", i+1, r)
		}
		*now = now.Add(time.Minute)
	}
	w, r := l.Allow(p, true)
	if r != LimitPhone {
		t.Fatalf("третье SMS за час: ждали лимит номера, получили %s", r)
	}
	if w <= 0 || w > time.Hour {
		t.Fatalf("ожидание должно быть до часа: %v", w)
	}
	// Telegram лимитом SMS не ограничен
	if _, r := l.Allow(p, false); r != "" {
		t.Fatalf("Telegram не должен упираться в лимит SMS: %s", r)
	}
	*now = now.Add(time.Hour)
	if _, r := l.Allow(p, true); r != "" {
		t.Fatalf("через час третье SMS должно пройти: %s", r)
	}
	*now = now.Add(time.Hour)
	if _, r := l.Allow(p, true); r != LimitPhone {
		t.Fatalf("четвёртое за сутки: ждали лимит номера, получили %q", r)
	}
	*now = now.Add(24 * time.Hour)
	if _, r := l.Allow(p, true); r != "" {
		t.Fatalf("через сутки снова можно: %s", r)
	}
}

func TestSendLimiterGlobalAndUndo(t *testing.T) {
	l, _ := newTestSendLimiter(0, 0, 0, 2)
	if _, r := l.Allow("998900000001", true); r != "" {
		t.Fatal(r)
	}
	if _, r := l.Allow("998900000002", true); r != "" {
		t.Fatal(r)
	}
	if _, r := l.Allow("998900000003", true); r != LimitGlobal {
		t.Fatalf("третье SMS по сервису: ждали общий лимит, получили %q", r)
	}
	// Eskiz не принял второе SMS — его не считаем
	l.Undo("998900000002")
	if _, r := l.Allow("998900000003", true); r != "" {
		t.Fatalf("после отмены неотправленного SMS место освободилось: %s", r)
	}
}

func TestSendLimiterAllowSMSSkipsCooldown(t *testing.T) {
	l, _ := newTestSendLimiter(time.Minute, 1, 0, 0)
	p := "998901112233"
	// код ушёл в Telegram — пауза отмечена
	if _, r := l.Allow(p, false); r != "" {
		t.Fatal(r)
	}
	// бот не достучался, в том же запросе уходим в SMS: паузу не применяем
	if _, r := l.AllowSMS(p); r != "" {
		t.Fatalf("запасное SMS в том же запросе должно пройти: %s", r)
	}
	// но лимит SMS на номер действует
	if _, r := l.AllowSMS(p); r != LimitPhone {
		t.Fatalf("второе SMS за час сверх лимита: ждали лимит номера, получили %q", r)
	}
}
