package engage

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/truck-delivery/platform/internal/domain/entity"
)

func boardAd(from, to, phone string, w float64, at time.Time) *entity.BoardAd {
	return &entity.BoardAd{ID: uuid.New(), Kind: entity.BoardKindCargo, FromCountry: "UZ", FromRegion: from,
		ToCountry: "RU", ToRegion: to, WeightKg: &w, VehicleType: "closed", PriceText: "6,5 млн",
		ContactPhone: phone, CreatedAt: at}
}

// Водитель с маршрутом получает грузы с доски: дубли из разных каналов
// склеиваются, сообщения не чаще раза в 20 минут, ночью тишина, лимит в сутки,
// выключатель работает, чужие маршруты не получают.
func TestBoardAlerts(t *testing.T) {
	r := newFake()
	n := &fakeNotifier{}
	s := svc(r, n)
	now := time.Date(2026, 11, 18, 10, 0, 0, 0, tz) // 10:00 по Ташкенту
	s.now = func() time.Time { return now }

	drv, other, off := uuid.New(), uuid.New(), uuid.New()
	r.routes = []*entity.RouteSubscription{
		{UserID: drv, FromCountry: "UZ", FromRegion: "Ташкент", ToCountry: "RU", IsActive: true},
		{UserID: other, FromRegion: "Бухара", IsActive: true},
		{UserID: off, FromRegion: "Ташкент", IsActive: true},
	}
	r.boardOff[off] = true

	s.board = newBoardAlerts(now.Add(-time.Minute))
	a1 := boardAd("Ташкент", "Москва", "+998 90 111 22 33", 20000, now)
	dup := boardAd("Ташкент", "Москва", "90-111-22-33", 20000, now.Add(time.Second)) // тот же груз из другого канала
	a2 := boardAd("Ташкент", "Казань", "+998 91 000 00 00", 10000, now.Add(2*time.Second))
	r.board = []*entity.BoardAd{a1, dup, a2}

	if got := s.RunBoardAlerts(context.Background()); got != 1 {
		t.Fatalf("ждали одно сообщение, отправлено %d: %+v", got, n.msgs)
	}
	m := n.msgs[0]
	if m.user != drv {
		t.Fatalf("сообщение ушло не тому: %v", m.user)
	}
	if !strings.Contains(m.title, "2 новых груза") || strings.Count(m.body, "•") != 2 {
		t.Fatalf("дубль не склеился или текст не тот: %q / %q", m.title, m.body)
	}
	if m.data["open"] != "board" || !strings.Contains(m.body, "Ташкент → Россия · Москва · 20 т · Тентованный · 6,5 млн") {
		t.Fatalf("кнопка или строка груза: %v / %q", m.data, m.body)
	}

	// новый груз через 5 минут ждёт окончания паузы
	now = now.Add(5 * time.Minute)
	a3 := boardAd("Ташкент", "Самара", "+998 93 333 33 33", 5000, now)
	r.board = append(r.board, a3)
	if got := s.RunBoardAlerts(context.Background()); got != 0 {
		t.Fatalf("пауза 20 минут не соблюдена: %d", got)
	}
	now = now.Add(16 * time.Minute)
	if got := s.RunBoardAlerts(context.Background()); got != 1 {
		t.Fatalf("после паузы груз должен уйти: %d", got)
	}
	last := n.msgs[len(n.msgs)-1]
	if last.data["open"] != "ad:"+a3.ID.String() || !strings.Contains(last.title, "Новый груз") {
		t.Fatalf("один груз — кнопка открывает его: %v %q", last.data, last.title)
	}

	// ночью копим, утром отправляем (груз старше 6 часов к утру уже не шлём)
	now = time.Date(2026, 11, 19, 2, 0, 0, 0, tz)
	r.board = append(r.board, boardAd("Ташкент", "Уфа", "+998 94 444 44 44", 7000, now))
	if got := s.RunBoardAlerts(context.Background()); got != 0 {
		t.Fatalf("ночью сообщений быть не должно: %d", got)
	}
	now = time.Date(2026, 11, 19, 7, 5, 0, 0, tz)
	if got := s.RunBoardAlerts(context.Background()); got != 1 {
		t.Fatalf("утром накопленное должно уйти: %d", got)
	}

	// лимит в сутки
	sentBefore := len(n.msgs)
	for i := 0; i < 30; i++ {
		now = now.Add(21 * time.Minute)
		r.board = append(r.board, boardAd("Ташкент", "Пермь", "+998 95 000 00 "+strings.Repeat("1", 2)+string(rune('0'+i%10)), float64(1000+i), now))
		s.RunBoardAlerts(context.Background())
	}
	day19 := 0
	for _, m := range n.msgs[sentBefore:] {
		_ = m
		day19++
	}
	if day19 > boardAlertDailyCap {
		t.Fatalf("за сутки больше %d сообщений: %d", boardAlertDailyCap, day19)
	}
	for _, m := range n.msgs {
		if m.user == off || m.user == other {
			t.Fatalf("сообщение ушло водителю без подходящего маршрута или с выключенной доской")
		}
	}
}

func TestBoardAlertMessageTail(t *testing.T) {
	now := time.Now()
	var ads []*entity.BoardAd
	for i := 0; i < 7; i++ {
		ads = append(ads, boardAd("Ташкент", "Москва", "", float64(i+1)*1000, now))
	}
	title, body, data := BoardAlertMessage(ads)
	if !strings.Contains(title, "7 новых грузов") || !strings.Contains(body, "и ещё 4 груза на доске") || data["open"] != "board" {
		t.Fatalf("%q / %q / %v", title, body, data)
	}
}
