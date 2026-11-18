package otp

import (
	"os"
	"strings"
	"sync"
	"time"
)

// Вход для проверяющих Google Play и App Store.
//
// Они не получат SMS на наш номер, поэтому для заранее названных номеров код
// постоянный. Задаётся на сервере: REVIEW_LOGINS="998901234567:123456,998...:654321".
// Код в репозиторий не попадает, номер без кода бесполезен, а перебор кода
// упирается в Limiter ниже.

// ReviewLogins — номер (только цифры) → постоянный код.
type ReviewLogins map[string]string

// LoadReviewLogins читает REVIEW_LOGINS. Записи с кривым номером или кодом
// пропускаются молча: опечатка в .env не должна ронять сервер или открывать вход.
func LoadReviewLogins() ReviewLogins {
	return ParseReviewLogins(os.Getenv("REVIEW_LOGINS"))
}

func ParseReviewLogins(raw string) ReviewLogins {
	out := ReviewLogins{}
	for _, item := range strings.Split(raw, ",") {
		phone, code, ok := strings.Cut(strings.TrimSpace(item), ":")
		if !ok {
			continue
		}
		p, c := Digits(phone), strings.TrimSpace(code)
		if len(p) < 9 || len(c) != 6 || !allDigits(c) {
			continue
		}
		out[p] = c
	}
	return out
}

// Code — постоянный код для номера, если номер в списке.
func (r ReviewLogins) Code(phone string) (string, bool) {
	c, ok := r[Digits(phone)]
	return c, ok
}

// Digits оставляет в номере только цифры: «+998 94 231-69-42» → «998942316942».
func Digits(s string) string {
	var b strings.Builder
	for _, ch := range s {
		if ch >= '0' && ch <= '9' {
			b.WriteRune(ch)
		}
	}
	return b.String()
}

// Limiter — защита от перебора кода: после MaxFails неверных попыток подряд
// номер блокируется на Lock. Шестизначный код без такого ограничения
// перебирается за минуты — и случайный, и тем более постоянный.
type Limiter struct {
	MaxFails int
	Lock     time.Duration
	now      func() time.Time

	mu    sync.Mutex
	state map[string]*attempts
}

type attempts struct {
	fails int
	until time.Time
}

func NewLimiter(maxFails int, lock time.Duration) *Limiter {
	return &Limiter{MaxFails: maxFails, Lock: lock, now: time.Now, state: map[string]*attempts{}}
}

// Blocked — заблокирован ли номер сейчас.
func (l *Limiter) Blocked(phone string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	a := l.state[Digits(phone)]
	return a != nil && l.now().Before(a.until)
}

// Fail отмечает неверный код и сообщает, заблокирован ли номер после этого.
func (l *Limiter) Fail(phone string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	key := Digits(phone)
	a := l.state[key]
	if a == nil {
		a = &attempts{}
		l.state[key] = a
	}
	if !a.until.IsZero() && !l.now().Before(a.until) {
		// блокировка истекла — считаем заново
		a.fails, a.until = 0, time.Time{}
	}
	a.fails++
	if a.fails >= l.MaxFails {
		a.until = l.now().Add(l.Lock)
		return true
	}
	return false
}

// Success сбрасывает счётчик после верного кода.
func (l *Limiter) Success(phone string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.state, Digits(phone))
}
