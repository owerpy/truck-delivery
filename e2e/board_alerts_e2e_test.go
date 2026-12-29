//go:build e2e

// Грузы с доски по «Моим маршрутам» на живом сервере (BOARD_ALERTS_TICK_SEC=2):
// новый груз доски → водителю сообщение с кнопкой «Открыть груз»; выключатель
// работает; второе сообщение не раньше чем через 20 минут.
package e2e

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/truck-delivery/platform/internal/domain/entity"
	"github.com/truck-delivery/platform/pkg/jwt"
)

func TestBoardAlertsEndToEnd(t *testing.T) {
	base, secret, dsn := os.Getenv("E2E_BASE"), os.Getenv("E2E_JWT_SECRET"), os.Getenv("TEST_DATABASE_URL")
	if base == "" || secret == "" || dsn == "" {
		t.Skip("E2E_BASE, E2E_JWT_SECRET, TEST_DATABASE_URL не заданы")
	}
	if h := time.Now().In(time.FixedZone("UZT", 5*3600)).Hour(); h >= 23 || h < 7 {
		t.Skip("ночью по Ташкенту уведомления о доске не отправляются")
	}
	tg := &fakeTG{}
	srv := &http.Server{Addr: "127.0.0.1:18999", Handler: tg}
	go func() { _ = srv.ListenAndServe() }()
	defer srv.Close()

	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	js := jwt.NewService(secret)
	seq := time.Now().UnixNano() % 1_000_000
	run := uuid.NewString()[:8]
	mk := func(tgID int64) (uuid.UUID, client) {
		id := uuid.New()
		if err := insertTestUser(ctx, pool, id, "97", "Водитель доски", "driver", tgID); err != nil {
			t.Fatal(err)
		}
		tok, _ := js.Generate(id, entity.RoleDriver, time.Hour)
		return id, client{t, base, tok}
	}
	tgBase := 7_000_000_000 + seq*10
	_, d1 := mk(tgBase + 1)
	_, d2 := mk(tgBase + 2)
	route := map[string]string{"from_country": "UZ", "from_region": "Наманган", "to_country": "RU", "vehicle_type": "refrigerator"}
	d1.do("POST", "/me/routes", route, 201)
	d2.do("POST", "/me/routes", route, 201)
	if lst := data(d1.do("GET", "/me/routes", nil, 200)); lst["board_alerts"] != true {
		t.Fatalf("board_alerts по умолчанию включены: %v", lst)
	}
	d2.do("PATCH", "/me/board-alerts", map[string]bool{"enabled": false}, 204)
	if lst := data(d2.do("GET", "/me/routes", nil, 200)); lst["board_alerts"] != false {
		t.Fatalf("board_alerts должен выключиться: %v", lst)
	}

	insert := func(to, phone string) uuid.UUID {
		id := uuid.New()
		if _, err := pool.Exec(ctx, `INSERT INTO board_ads (id, kind, from_country, from_region, to_country, to_region,
				weight_kg, vehicle_type, price_text, contact_phone, original_text, source_channel, source_msg_id, created_at)
			VALUES ($1,'cargo','UZ','Наманган','RU',$2,20000,'refrigerator','5 млн',$3,$4,'@e2e_board',$5,NOW())`,
			id, to, phone, "Наманган - "+to+"\n20 т, реф\n5 млн\n"+run, time.Now().UnixNano()); err != nil {
			t.Fatal(err)
		}
		return id
	}
	ad := insert("Москва", "+998 90 "+run[:3])

	m := tg.wait(t, tgBase+1, "Новый груз по вашему маршруту")
	if !strings.Contains(m.Text, "Наманган → Россия · Москва · 20 т · Рефрижератор · 5 млн") {
		t.Fatalf("текст: %s", m.Text)
	}
	btn := ""
	if len(m.Markup.Inline) > 0 && len(m.Markup.Inline[0]) > 0 {
		btn = m.Markup.Inline[0][0].Text + " " + m.Markup.Inline[0][0].WebApp.URL
	}
	if !strings.Contains(btn, "Открыть груз") || !strings.Contains(btn, "open=ad%3A"+ad.String()) && !strings.Contains(btn, "open=ad:"+ad.String()) {
		t.Fatalf("кнопка: %q", btn)
	}

	// второй груз: первому водителю — пауза 20 минут, второму — выключено
	insert("Казань", "+998 91 "+run[:3])
	time.Sleep(5 * time.Second)
	tg.none(t, tgBase+2, "груз")
	n := 0
	for _, s := range tg.all() {
		if strings.HasPrefix(s, fmt.Sprintf("%d:", tgBase+1)) {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("первому водителю должно быть одно сообщение за 20 минут, пришло %d", n)
	}
}
