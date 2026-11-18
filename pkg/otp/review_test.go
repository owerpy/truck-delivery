package otp

import (
	"testing"
	"time"
)

func TestParseReviewLogins(t *testing.T) {
	r := ParseReviewLogins(" +998 94 231-69-42:483920 , 998901112233:12345, bad, 998:111111, 998907776655:abcdef,998935554433:000777")
	if c, ok := r.Code("+998942316942"); !ok || c != "483920" {
		t.Fatalf("номер с пробелами и плюсом не распознан: %q %v", c, ok)
	}
	if c, ok := r.Code("998935554433"); !ok || c != "000777" {
		t.Fatalf("второй номер: %q %v", c, ok)
	}
	if len(r) != 2 {
		t.Fatalf("кривые записи должны пропускаться, получили %v", r)
	}
	if _, ok := r.Code("+998901112233"); ok {
		t.Fatal("пятизначный код не должен приниматься")
	}
	if len(ParseReviewLogins("")) != 0 {
		t.Fatal("пустая переменная — пустой список")
	}
}

func TestLimiterBlocksAfterFailsAndUnlocks(t *testing.T) {
	now := time.Date(2026, 11, 18, 10, 0, 0, 0, time.UTC)
	l := NewLimiter(5, 15*time.Minute)
	l.now = func() time.Time { return now }
	phone := "+998 94 231 69 42"
	for i := 1; i <= 4; i++ {
		if l.Fail(phone) || l.Blocked(phone) {
			t.Fatalf("заблокирован раньше времени на попытке %d", i)
		}
	}
	if !l.Fail("998942316942") || !l.Blocked(phone) {
		t.Fatal("после 5 неверных попыток номер должен блокироваться (в любом формате записи)")
	}
	if l.Blocked("998900000000") {
		t.Fatal("блокировка одного номера не должна задевать другой")
	}
	now = now.Add(16 * time.Minute)
	if l.Blocked(phone) {
		t.Fatal("блокировка должна сниматься через 15 минут")
	}
	if l.Fail(phone) {
		t.Fatal("после истечения блокировки счёт начинается заново")
	}
	l.Success(phone)
	for i := 0; i < 4; i++ {
		l.Fail(phone)
	}
	if l.Blocked(phone) {
		t.Fatal("успешный вход сбрасывает счётчик")
	}
}
