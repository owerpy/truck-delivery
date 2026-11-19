//go:build e2e

// Бронь с подтверждением на живом сервере: своя цена, отказ заказчика, повтор
// запрещён, подтверждение, этапы до подтверждения закрыты, просрочка (сама
// подтверждается по цене заказчика / возвращается в поиск со своей ценой),
// отказ водителя от брони, машина не подходит, старый клиент без тела запроса.
package e2e

import (
	"context"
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

func TestReservationEndToEnd(t *testing.T) {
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
	tgBase := (time.Now().UnixNano()%1_000_000 + 5_000_000) * 10
	mk := func(role entity.Role, name string, tgID int64) (uuid.UUID, client) {
		id := uuid.New()
		if err := insertTestUser(ctx, pool, id, "93", name, string(role), tgID); err != nil {
			t.Fatal(err)
		}
		tok, _ := js.Generate(id, role, time.Hour)
		return id, client{t, base, tok}
	}
	profile := func(userID uuid.UUID) uuid.UUID {
		p := uuid.New()
		if _, err := pool.Exec(ctx, `INSERT INTO driver_profiles (id, user_id, license_no) VALUES ($1,$2,'R1')`, p, userID); err != nil {
			t.Fatal(err)
		}
		return p
	}
	_, customer := mk(entity.RoleCustomer, "ООО Бронь", tgBase+1)
	d1ID, d1 := mk(entity.RoleDriver, "Первый Водитель", tgBase+2)
	d2ID, d2 := mk(entity.RoleDriver, "Второй Водитель", tgBase+3)
	d3ID, d3 := mk(entity.RoleDriver, "Маленькая Машина", tgBase+4)
	profile(d1ID)
	profile(d2ID)
	p3 := profile(d3ID)
	if _, err := pool.Exec(ctx, `INSERT INTO vehicles (driver_id, plate_number, type, capacity_kg, volume_m3)
		VALUES ($1,$2,'labo',800,3)`, p3, "R"+uuid.NewString()[:8]); err != nil {
		t.Fatal(err)
	}
	newOrder := func() string {
		o := data(customer.do("POST", "/orders", map[string]any{
			"load_address": "Ташкент, Чиланзар", "unload_address": "Бухара", "from_country": "UZ", "from_region": "Ташкент",
			"to_country": "UZ", "to_region": "Бухара", "cargo_desc": "Мебель", "weight_kg": 4000, "volume_m3": 20,
			"vehicle_type": "closed", "delivery_type": "local",
		}, 201))
		return o["id"].(string)
	}
	get := func(c client, id string) map[string]any { return data(c.do("GET", "/orders/"+id, nil, 200)) }
	expire := func(id string) {
		if _, err := pool.Exec(ctx, `UPDATE orders SET reserved_until = NOW() - interval '1 minute' WHERE id = $1`, id); err != nil {
			t.Fatal(err)
		}
	}
	waitFor := func(id, field, want string) map[string]any {
		deadline := time.Now().Add(12 * time.Second)
		for time.Now().Before(deadline) {
			o := get(customer, id)
			if o[field] == want {
				return o
			}
			time.Sleep(300 * time.Millisecond)
		}
		t.Fatalf("заявка %s: %s ≠ %s", id, field, want)
		return nil
	}

	// ── 1. своя цена → заказчику «предлагает», этапы закрыты, второй не может взять ──
	o1 := newOrder()
	d3.do("PATCH", "/orders/"+o1+"/accept", nil, 409) // 800 кг на 4 т — не подходит
	r := data(d1.do("PATCH", "/orders/"+o1+"/accept", map[string]any{"offer_price": 2_000_000}, 200))
	if r["confirm_state"] != "pending" || r["offered_price"] != float64(2_000_000) || r["reserved_until"] == nil {
		t.Fatalf("бронь: %v", r)
	}
	m := tg.wait(t, tgBase+1, "предлагает свою цену")
	if !strings.Contains(m.Text, "2 000 000 сум") || !strings.Contains(m.Markup.Inline[0][0].WebApp.URL, "open=order%3A"+o1) {
		t.Fatalf("сообщение заказчику: %+v", m)
	}
	res := d1.do("PATCH", "/orders/"+o1+"/to-pickup", nil, 409)
	if e, _ := res["error"].(string); !strings.Contains(e, "подтверждения заказчика") {
		t.Fatalf("этап до подтверждения: %v", res)
	}
	d2.do("PATCH", "/orders/"+o1+"/accept", nil, 409)
	if o := get(customer, o1); o["status"] != "driver_picked" || o["confirm_state"] != "pending" || o["driver"] == nil {
		t.Fatalf("заказчик видит бронь: %v", o)
	}

	// ── 1б. то же уведомление лежит под колокольчиком, прочитать — счётчик 0 ──
	feed := data(customer.do("GET", "/me/notifications", nil, 200))
	items, _ := feed["items"].([]any)
	if len(items) == 0 || feed["unread"].(float64) < 1 {
		t.Fatalf("лента уведомлений пуста: %v", feed)
	}
	first := items[0].(map[string]any)
	if !strings.Contains(first["title"].(string)+first["body"].(string), "предлагает свою цену") || first["open"] != "order:"+o1 || first["read_at"] != nil {
		t.Fatalf("уведомление в ленте: %v", first)
	}
	customer.do("POST", "/me/notifications/read", map[string]any{"id": first["id"]}, 204)
	if u := data(customer.do("GET", "/me/notifications/unread", nil, 200)); u["unread"].(float64) != feed["unread"].(float64)-1 {
		t.Fatalf("после прочтения одного: %v", u)
	}
	customer.do("POST", "/me/notifications/read", nil, 204)
	if u := data(customer.do("GET", "/me/notifications/unread", nil, 200)); u["unread"].(float64) != 0 {
		t.Fatalf("после «прочитать все»: %v", u)
	}
	customer.do("POST", "/me/notifications/read", map[string]any{"id": "x"}, 400)
	if f := data(d2.do("GET", "/me/notifications", nil, 200)); len(f["items"].([]any)) != 0 {
		t.Fatalf("чужие уведомления видны: %v", f)
	}

	// ── 2. заказчик просит другого → водитель узнаёт, повторно взять нельзя ──
	customer.do("PATCH", "/orders/"+o1+"/decline-driver", nil, 200)
	tg.wait(t, tgBase+2, "выбрал другого водителя")
	if o := get(customer, o1); o["status"] != "searching" || o["confirm_state"] != "confirmed" || o["driver"] != nil {
		t.Fatalf("после отказа: %v", o)
	}
	d1.do("PATCH", "/orders/"+o1+"/accept", nil, 409)
	customer.do("PATCH", "/orders/"+o1+"/confirm-driver", nil, 409) // брони нет

	// ── 3. второй берёт по цене заказчика (старый клиент — пустое тело) → подтверждение ──
	d2.do("PATCH", "/orders/"+o1+"/accept", nil, 200)
	tg.wait(t, tgBase+1, "Водитель хочет взять заявку")
	d1.do("PATCH", "/orders/"+o1+"/confirm-driver", nil, 403) // водитель не может подтверждать
	c := data(customer.do("PATCH", "/orders/"+o1+"/confirm-driver", nil, 200))
	if c["confirm_state"] != "confirmed" {
		t.Fatalf("подтверждение: %v", c)
	}
	tg.wait(t, tgBase+3, "Заказчик подтвердил")
	d2.do("PATCH", "/orders/"+o1+"/to-pickup", nil, 200)
	d2.do("PATCH", "/orders/"+o1+"/release", nil, 409) // уже подтверждено — снимать бронь поздно

	// ── 4. просрочка по цене заказчика → подтверждается сама ──
	o2 := newOrder()
	d1.do("PATCH", "/orders/"+o2+"/accept", nil, 200)
	expire(o2)
	waitFor(o2, "confirm_state", "confirmed")
	if o := get(customer, o2); o["status"] != "driver_picked" || o["driver"] == nil {
		t.Fatalf("авто-подтверждение: %v", o)
	}
	tg.wait(t, tgBase+1, "Водитель подтверждён")
	tg.wait(t, tgBase+2, "бронь подтверждена автоматически")

	// ── 5. просрочка со своей ценой → в поиск, цена заказчика не меняется ──
	o3 := newOrder()
	before := get(customer, o3)["total_cost"]
	d3.do("PATCH", "/orders/"+o3+"/accept", map[string]any{"offer_price": 9_000_000}, 409) // машина всё ещё мала
	if _, err := pool.Exec(ctx, `UPDATE vehicles SET capacity_kg = 5000 WHERE driver_id = $1`, p3); err != nil {
		t.Fatal(err)
	}
	d3.do("PATCH", "/orders/"+o3+"/accept", map[string]any{"offer_price": 9_000_000}, 200)
	expire(o3)
	o := waitFor(o3, "status", "searching")
	if o["total_cost"] != before || o["offered_price"] != nil || o["driver"] != nil {
		t.Fatalf("после просрочки своей цены: %v", o)
	}
	tg.wait(t, tgBase+4, "Заказчик не ответил")
	tg.wait(t, tgBase+1, "Предложение водителя истекло")

	// ── 6. подтверждение своей цены меняет цену заявки; отказ водителя от брони ──
	d3.do("PATCH", "/orders/"+o3+"/accept", map[string]any{"offer_price": 2_500_000}, 200)
	d3.do("PATCH", "/orders/"+o3+"/release", nil, 200)
	tg.wait(t, tgBase+1, "Водитель отказался")
	if o := get(customer, o3); o["status"] != "searching" {
		t.Fatalf("после отказа водителя: %v", o)
	}
	d3.do("PATCH", "/orders/"+o3+"/accept", map[string]any{"offer_price": 2_500_000}, 200)
	if c := data(customer.do("PATCH", "/orders/"+o3+"/confirm-driver", nil, 200)); c["total_cost"] != float64(2_500_000) {
		t.Fatalf("цена после подтверждения: %v", c["total_cost"])
	}
	d3.do("PATCH", "/orders/"+o3+"/accept", map[string]any{"offer_price": -5}, 409) // уже не в поиске
}
