//go:build e2e

// Сквозная проверка удержания: настоящий сервер, настоящая Postgres и
// поддельный Telegram, который запоминает, кому и с какой кнопкой ушли сообщения.
//
// Запуск:
//  1. база с миграциями, сервер с TELEGRAM_BOT_TOKEN=e2e, TELEGRAM_API_BASE=http://127.0.0.1:18999,
//     TG_WEBAPP_URL=https://tma.example/app, JWT_SECRET=<секрет>;
//  2. E2E_BASE=http://127.0.0.1:18080/api/v1 E2E_JWT_SECRET=<секрет> TEST_DATABASE_URL=... go test -tags e2e ./e2e/
package e2e

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/truck-delivery/platform/internal/domain/entity"
	"github.com/truck-delivery/platform/pkg/jwt"
)

type tgMsg struct {
	ChatID int64  `json:"chat_id"`
	Text   string `json:"text"`
	Markup struct {
		Inline [][]struct {
			Text   string `json:"text"`
			WebApp struct {
				URL string `json:"url"`
			} `json:"web_app"`
		} `json:"inline_keyboard"`
	} `json:"reply_markup"`
}

type fakeTG struct {
	mu   sync.Mutex
	msgs []tgMsg
}

func (f *fakeTG) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if strings.HasSuffix(r.URL.Path, "/getUpdates") {
		time.Sleep(200 * time.Millisecond)
		_, _ = w.Write([]byte(`{"ok":true,"result":[]}`))
		return
	}
	body, _ := io.ReadAll(r.Body)
	var m tgMsg
	_ = json.Unmarshal(body, &m)
	f.mu.Lock()
	f.msgs = append(f.msgs, m)
	f.mu.Unlock()
	_, _ = w.Write([]byte(`{"ok":true,"result":{}}`))
}

// wait ждёт сообщение в чат chat, содержащее substr.
func (f *fakeTG) wait(t *testing.T, chat int64, substr string) tgMsg {
	t.Helper()
	deadline := time.Now().Add(6 * time.Second)
	for time.Now().Before(deadline) {
		f.mu.Lock()
		for _, m := range f.msgs {
			if m.ChatID == chat && strings.Contains(m.Text, substr) {
				f.mu.Unlock()
				return m
			}
		}
		f.mu.Unlock()
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("в чат %d не пришло сообщение с «%s». Были: %+v", chat, substr, f.all())
	return tgMsg{}
}

func (f *fakeTG) none(t *testing.T, chat int64, substr string) {
	t.Helper()
	time.Sleep(700 * time.Millisecond)
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, m := range f.msgs {
		if m.ChatID == chat && strings.Contains(m.Text, substr) {
			t.Fatalf("в чат %d не должно было прийти «%s»", chat, substr)
		}
	}
}

func (f *fakeTG) all() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []string
	for _, m := range f.msgs {
		out = append(out, fmt.Sprintf("%d: %s", m.ChatID, strings.ReplaceAll(m.Text, "\n", " / ")))
	}
	return out
}

type client struct {
	t     *testing.T
	base  string
	token string
}

func (c client) do(method, path string, body any, wantStatus int) map[string]any {
	c.t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, c.base+path, rd)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != wantStatus {
		c.t.Fatalf("%s %s: статус %d, ждали %d: %s", method, path, resp.StatusCode, wantStatus, raw)
	}
	out := map[string]any{}
	_ = json.Unmarshal(raw, &out)
	return out
}

func data(m map[string]any) map[string]any {
	d, _ := m["data"].(map[string]any)
	return d
}

func TestEngagementEndToEnd(t *testing.T) {
	base, secret, dsn := os.Getenv("E2E_BASE"), os.Getenv("E2E_JWT_SECRET"), os.Getenv("TEST_DATABASE_URL")
	if base == "" || secret == "" || dsn == "" {
		t.Skip("E2E_BASE, E2E_JWT_SECRET, TEST_DATABASE_URL не заданы")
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
	mk := func(role entity.Role, name string, tgID int64) (uuid.UUID, client) {
		id := uuid.New()
		phone := fmt.Sprintf("+99890%07d", (seq*7+tgID)%10_000_000)
		if _, err := pool.Exec(ctx, `INSERT INTO users (id, phone, full_name, role, status, telegram_id)
			VALUES ($1,$2,$3,$4,'active',$5)`, id, phone, name, string(role), tgID); err != nil {
			t.Fatal(err)
		}
		tok, _ := js.Generate(id, role, time.Hour)
		return id, client{t, base, tok}
	}
	tgBase := seq * 10
	_, customer := mk(entity.RoleCustomer, "ООО Тест Мебель", tgBase+1)
	driverID, driver := mk(entity.RoleDriver, "Тестов Водитель", tgBase+2)
	fleetID, fleet := mk(entity.RoleFleetOwner, "Тест Автопарк", tgBase+3)
	_, stranger := mk(entity.RoleDriver, "Чужой Водитель", tgBase+4)
	drvProfile, strangerProfile := uuid.New(), uuid.New()
	_, _ = pool.Exec(ctx, `INSERT INTO driver_profiles (id, user_id, license_no) VALUES ($1,$2,'AA1')`, drvProfile, driverID)
	var strangerUser uuid.UUID
	_ = pool.QueryRow(ctx, `SELECT id FROM users WHERE telegram_id=$1`, tgBase+4).Scan(&strangerUser)
	_, _ = pool.Exec(ctx, `INSERT INTO driver_profiles (id, user_id, license_no) VALUES ($1,$2,'AA2')`, strangerProfile, strangerUser)
	fleetRow := uuid.New()
	_, _ = pool.Exec(ctx, `INSERT INTO fleets (id, owner_id, name) VALUES ($1,$2,'Тест парк')`, fleetRow, fleetID)
	_, _ = pool.Exec(ctx, `INSERT INTO fleet_members (fleet_id, driver_id) VALUES ($1,$2)`, fleetRow, drvProfile)

	// ── мои маршруты ──
	driver.do("POST", "/me/routes", map[string]string{"from_region": "Атлантида"}, 400)
	driver.do("POST", "/me/routes", map[string]string{}, 400)
	r := data(driver.do("POST", "/me/routes", map[string]string{"from_country": "UZ", "from_region": "Ташкент"}, 201))
	if r["title"] != "Ташкент → любая область" {
		t.Fatalf("название маршрута: %v", r["title"])
	}
	fleet.do("POST", "/me/routes", map[string]string{"to_country": "UZ", "to_region": "Самарканд", "vehicle_type": "closed"}, 201)
	customer.do("GET", "/me/routes", nil, 403)
	lst := data(driver.do("GET", "/me/routes", nil, 200))
	if len(lst["routes"].([]any)) != 1 || lst["digest_enabled"] != true {
		t.Fatalf("список маршрутов: %v", lst)
	}

	// ── обратный груз заранее: из Самарканда домой ──
	customer.do("POST", "/orders", map[string]any{
		"load_address": "Самарканд, склад", "unload_address": "Ташкент", "from_country": "UZ", "from_region": "Самарканд",
		"to_country": "UZ", "to_region": "Ташкент", "cargo_desc": "Плитка", "weight_kg": 15000, "volume_m3": 30,
		"vehicle_type": "closed", "delivery_type": "local",
	}, 201)

	// ── новая заявка → водителю и автопарку с кнопкой, заказчику — нет ──
	o := data(customer.do("POST", "/orders", map[string]any{
		"load_address": "Ташкент, Юнусабад", "unload_address": "Самарканд, рынок", "from_country": "UZ", "from_region": "Ташкент",
		"to_country": "UZ", "to_region": "Самарканд", "cargo_desc": "Мебель", "weight_kg": 18000, "volume_m3": 82,
		"vehicle_type": "closed", "delivery_type": "local",
	}, 201))
	orderID := o["id"].(string)
	if cost, _ := o["total_cost"].(float64); cost <= 150_000 { // больше одной базы: учтено расстояние
		t.Fatalf("у новой заявки должна быть цена по тарифу: %v", o["total_cost"])
	}
	m := tg.wait(t, tgBase+2, "Новый груз по вашему маршруту")
	if !strings.Contains(m.Text, "Ташкент → Самарканд · 18 т · Тентованный") {
		t.Fatalf("текст: %s", m.Text)
	}
	if len(m.Markup.Inline) != 1 || !strings.Contains(m.Markup.Inline[0][0].WebApp.URL, "open=order%3A"+orderID) {
		t.Fatalf("кнопка должна открывать заявку в мини-аппе: %+v", m.Markup)
	}
	tg.wait(t, tgBase+3, "Новый груз по вашему маршруту")
	tg.none(t, tgBase+1, "Новый груз")

	// ── водитель принимает → заказчику «Водитель найден», водителю — обратный груз ──
	driver.do("PATCH", "/orders/"+orderID+"/accept", nil, 200)
	tg.wait(t, tgBase+1, "Водитель найден")
	ret := tg.wait(t, tgBase+2, "Не возвращайтесь пустым")
	if !strings.Contains(ret.Text, "обратно домой (Ташкент)") || !strings.Contains(ret.Markup.Inline[0][0].WebApp.URL, "open=return%3A"+orderID) {
		t.Fatalf("обратный груз: %+v", ret)
	}
	rl := data(driver.do("GET", "/orders/"+orderID+"/return-loads", nil, 200))
	items := rl["orders"].([]any)
	if len(items) < 1 || items[0].(map[string]any)["goes_home"] != true || rl["title"] != "Самарканд и рядом" {
		t.Fatalf("список обратного груза: %v", rl)
	}
	stranger.do("GET", "/orders/"+orderID+"/return-loads", nil, 403)

	// ── рейс до конца → заработок и цель ──
	for _, step := range []string{"to-pickup", "arrived", "start", "complete"} {
		driver.do("PATCH", "/orders/"+orderID+"/"+step, nil, 200)
	}
	tg.wait(t, tgBase+2, "Рейс завершён")
	driver.do("PUT", "/me/goal", map[string]float64{"weekly_goal_uzs": -5}, 400)
	driver.do("PUT", "/me/goal", map[string]float64{"weekly_goal_uzs": 20_000_000}, 204)
	e := data(driver.do("GET", "/drivers/me/earnings", nil, 200))
	week := e["week"].(map[string]any)
	if week["trips"].(float64) != 1 || week["earned"].(float64) != o["total_cost"].(float64) {
		t.Fatalf("заработок недели: %v (цена заявки %v)", week, o["total_cost"])
	}
	if e["weekly_goal"].(float64) != 20_000_000 || e["goal_pct"].(float64) <= 0 || len(e["days"].([]any)) != 7 {
		t.Fatalf("цель и дни: %v", e)
	}
	fe := data(fleet.do("GET", "/fleet/earnings", nil, 200))
	if fe["month"].(map[string]any)["trips"].(float64) != 1 || len(fe["drivers"].([]any)) != 1 {
		t.Fatalf("выручка автопарка: %v", fe)
	}

	// ── постоянные водители и повтор заявки ──
	customer.do("POST", "/me/favorite-drivers", map[string]string{"driver_id": strangerProfile.String()}, 400)
	fav := data(customer.do("GET", "/me/favorite-drivers", nil, 200))
	if len(fav["recent"].([]any)) != 1 || len(fav["favorites"].([]any)) != 0 {
		t.Fatalf("недавние водители: %v", fav)
	}
	customer.do("POST", "/me/favorite-drivers", map[string]string{"driver_id": drvProfile.String()}, 204)
	fav = data(customer.do("GET", "/me/favorite-drivers", nil, 200))
	f0 := fav["favorites"].([]any)[0].(map[string]any)
	if f0["name"] != "Тестов Водитель" || f0["trips_together"].(float64) != 1 {
		t.Fatalf("избранный водитель: %v", f0)
	}
	driver.do("GET", "/me/favorite-drivers", nil, 403)
	rep := data(customer.do("POST", "/orders/"+orderID+"/repeat", map[string]any{}, 201))
	if rep["id"] == orderID || rep["from_region"] != "Ташкент" || rep["status"] != "searching" {
		t.Fatalf("повтор заявки: %v", rep)
	}
	tg.wait(t, tgBase+2, "⭐ ООО Тест Мебель ищет машину")
	fr := customer.do("GET", "/me/frequent-routes", nil, 200)["data"].([]any)
	if fr[0].(map[string]any)["route"] != "Ташкент → Самарканд" || fr[0].(map[string]any)["count"].(float64) != 2 {
		t.Fatalf("частые маршруты: %v", fr)
	}
	cr := data(customer.do("GET", "/me/report", nil, 200))
	if cr["completed"].(float64) != 1 || cr["orders"].(float64) != 3 || cr["amount"].(float64) != o["total_cost"].(float64) {
		t.Fatalf("отчёт заказчика: %v", cr)
	}
	dr := data(driver.do("GET", "/me/report", nil, 200))
	if dr["amount"].(float64) != o["total_cost"].(float64) || dr["role"] != "driver" {
		t.Fatalf("отчёт водителя: %v", dr)
	}
	customer.do("GET", "/me/report?month=ноябрь", nil, 400)
	customer.do("DELETE", "/me/favorite-drivers/"+drvProfile.String(), nil, 204)

	// ── выключенный маршрут больше не присылает заявки ──
	rid := lst["routes"].([]any)[0].(map[string]any)["id"].(string)
	driver.do("PATCH", "/me/routes/"+rid, map[string]bool{"is_active": false}, 204)
	fleet.do("DELETE", "/me/routes/"+rid, nil, 404)
	before := len(tg.all())
	customer.do("POST", "/orders/"+orderID+"/repeat", map[string]any{"notify_favorites": false}, 201)
	time.Sleep(900 * time.Millisecond)
	for _, line := range tg.all()[before:] {
		if strings.HasPrefix(line, fmt.Sprint(tgBase+2)+":") {
			t.Fatalf("водитель с выключенным маршрутом получил: %s", line)
		}
	}
	driver.do("PATCH", "/me/digest", map[string]bool{"enabled": false}, 204)
	if data(driver.do("GET", "/me/routes", nil, 200))["digest_enabled"] != false {
		t.Fatal("утренняя сводка должна выключаться")
	}
	driver.do("DELETE", "/me/routes/"+rid, nil, 204)
}
