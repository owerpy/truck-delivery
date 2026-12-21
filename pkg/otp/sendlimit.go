package otp

import (
	"sync"
	"time"
)

// SendLimiter — сколько раз можно отправить код.
//
// Telegram бесплатен, а каждое SMS стоит денег. Ботам выгодно гонять
// запросы на чужие номера (SMS-накрутка), поэтому для SMS лимиты строже:
//   - пауза между запросами на один номер в один канал (Cooldown). Каналы
//     считаются отдельно: если код ушёл в Telegram, а Telegram под рукой нет,
//     SMS можно попросить сразу, не дожидаясь минуты;
//   - не больше PerHour и PerDay SMS на номер;
//   - не больше GlobalPerDay SMS на весь сервис за сутки — последний рубеж,
//     если накрутка идёт по многим номерам сразу: баланс Eskiz не обнулится.
//
// Лимиты держатся в памяти: после перезапуска счётчики начинаются заново.
// Для защиты от накрутки этого достаточно, а базу на каждую отправку не дёргаем.
type SendLimiter struct {
	Cooldown     time.Duration
	PerHour      int
	PerDay       int
	GlobalPerDay int

	now    func() time.Time
	mu     sync.Mutex
	phones map[string]*sendState
	global []time.Time // время SMS за последние сутки по всему сервису
}

type sendState struct {
	lastTG  time.Time   // последний код в Telegram
	lastSMS time.Time   // последнее SMS
	sms     []time.Time // SMS за последние сутки
}

// LimitReason — почему отказали. Приложению нужна причина, чтобы написать
// человеку правильную фразу ("подождите минуту" или "попробуйте завтра").
type LimitReason string

const (
	LimitCooldown LimitReason = "cooldown" // слишком часто, подождать немного
	LimitPhone    LimitReason = "phone"    // исчерпан лимит SMS на номер
	LimitGlobal   LimitReason = "global"   // исчерпан суточный лимит сервиса
)

func NewSendLimiter(cooldown time.Duration, perHour, perDay, globalPerDay int) *SendLimiter {
	return &SendLimiter{
		Cooldown:     cooldown,
		PerHour:      perHour,
		PerDay:       perDay,
		GlobalPerDay: globalPerDay,
		now:          time.Now,
		phones:       map[string]*sendState{},
	}
}

// Allow проверяет запрос и, если можно, сразу учитывает его — проверка и
// учёт под одной блокировкой, иначе два одновременных запроса прошли бы оба.
// sms=false — код уходит в Telegram: действует только пауза.
// Возвращает 0 и "" при разрешении, иначе — сколько ждать и причину.
func (l *SendLimiter) Allow(phone string, sms bool) (time.Duration, LimitReason) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	key := Digits(phone)
	st := l.phones[key]
	if st == nil {
		st = &sendState{}
		l.phones[key] = st
	}
	st.sms = since(st.sms, now.Add(-24*time.Hour))

	last := st.lastTG
	if sms {
		last = st.lastSMS
	}
	if l.Cooldown > 0 && !last.IsZero() {
		if wait := last.Add(l.Cooldown).Sub(now); wait > 0 {
			return wait, LimitCooldown
		}
	}
	if sms {
		if wait, reason := l.takeSMS(st, now); reason != "" {
			return wait, reason
		}
	} else {
		st.lastTG = now
	}
	l.gc(now)
	return 0, ""
}

// AllowSMS — только лимиты SMS, без паузы. Нужен, когда код не дошёл в
// Telegram и уходит в SMS в том же запросе.
func (l *SendLimiter) AllowSMS(phone string) (time.Duration, LimitReason) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	key := Digits(phone)
	st := l.phones[key]
	if st == nil {
		st = &sendState{}
		l.phones[key] = st
	}
	st.sms = since(st.sms, now.Add(-24*time.Hour))
	return l.takeSMS(st, now)
}

// takeSMS проверяет лимиты SMS и, если можно, учитывает одно SMS.
// Вызывается под l.mu.
func (l *SendLimiter) takeSMS(st *sendState, now time.Time) (time.Duration, LimitReason) {
	if l.PerHour > 0 {
		hour := since(st.sms, now.Add(-time.Hour))
		if len(hour) >= l.PerHour {
			return hour[0].Add(time.Hour).Sub(now), LimitPhone
		}
	}
	if l.PerDay > 0 && len(st.sms) >= l.PerDay {
		return st.sms[0].Add(24 * time.Hour).Sub(now), LimitPhone
	}
	l.global = since(l.global, now.Add(-24*time.Hour))
	if l.GlobalPerDay > 0 && len(l.global) >= l.GlobalPerDay {
		return l.global[0].Add(24 * time.Hour).Sub(now), LimitGlobal
	}
	st.sms = append(st.sms, now)
	st.lastSMS = now
	l.global = append(l.global, now)
	return 0, ""
}

// Undo снимает учёт последнего SMS, если оно так и не ушло (Eskiz отказал):
// человек не виноват, что провайдер упал, и не должен ждать лимит.
// Паузу оставляем — она защищает от повторов в цикле.
func (l *SendLimiter) Undo(phone string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if st := l.phones[Digits(phone)]; st != nil && len(st.sms) > 0 {
		st.sms = st.sms[:len(st.sms)-1]
	}
	if n := len(l.global); n > 0 {
		l.global = l.global[:n-1]
	}
}

// since оставляет отметки не раньше from (список упорядочен по времени).
func since(ts []time.Time, from time.Time) []time.Time {
	i := 0
	for i < len(ts) && ts[i].Before(from) {
		i++
	}
	return ts[i:]
}

// gc выбрасывает номера, по которым давно ничего не было, — чтобы карта не
// росла бесконечно. Делаем редко: только когда номеров накопилось много.
func (l *SendLimiter) gc(now time.Time) {
	if len(l.phones) < 10000 {
		return
	}
	for k, st := range l.phones {
		if now.Sub(st.lastTG) > 24*time.Hour && now.Sub(st.lastSMS) > 24*time.Hour {
			delete(l.phones, k)
		}
	}
}
