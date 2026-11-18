//go:build e2e

// Доверие на живом сервере: админ проверяет права → водителю сообщение и значок
// «Проверен» на карточке у заказчика; «рынок» заявки виден только её заказчику.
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

func TestTrustEndToEnd(t *testing.T) {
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
	seq := time.Now().UnixNano()%1_000_000 + 3_000_000
	mk := func(role entity.Role, name string, tgID int64) (uuid.UUID, client) {
		id := uuid.New()
		if err := insertTestUser(ctx, pool, id, "91", name, string(role), tgID); err != nil {
			t.Fatal(err)
		}
		tok, _ := js.Generate(id, role, time.Hour)
		return id, client{t, base, tok}
	}
	tgBase := seq * 10
	_, customer := mk(entity.RoleCustomer, "ООО Доверие", tgBase+1)
	driverID, driver := mk(entity.RoleDriver, "Проверкин Водитель", tgBase+2)
	_, other := mk(entity.RoleCustomer, "Чужой Заказчик", tgBase+3)
	_, admin := mk(entity.RoleAdmin, "Админ Тест", tgBase+4)
	prof, docID := uuid.New(), uuid.New()
	if _, err := pool.Exec(ctx, `INSERT INTO driver_profiles (id, user_id, license_no) VALUES ($1,$2,'AB7')`, prof, driverID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO driver_documents (id, driver_id, doc_type, doc_number, status)
		VALUES ($1,$2,'license','AB 1234567','pending')`, docID, prof); err != nil {
		t.Fatal(err)
	}

	// ── заявка и «рынок» ──
	o := data(customer.do("POST", "/orders", map[string]any{
		"load_address": "Ташкент, Чиланзар", "unload_address": "Бухара", "from_country": "UZ", "from_region": "Ташкент",
		"to_country": "UZ", "to_region": "Бухара", "cargo_desc": "Цемент", "weight_kg": 10000, "volume_m3": 20,
		"vehicle_type": "closed", "delivery_type": "local",
	}, 201))
	orderID := o["id"].(string)
	mk2 := data(customer.do("GET", "/orders/"+orderID+"/market", nil, 200))
	for _, k := range []string{"online_near", "watching", "typical_accept_min"} {
		if _, ok := mk2[k].(float64); !ok {
			t.Fatalf("market без %s: %v", k, mk2)
		}
	}
	other.do("GET", "/orders/"+orderID+"/market", nil, 403)
	driver.do("GET", "/orders/"+orderID+"/market", nil, 403)

	// ── аналитика в админке ──
	customer.do("GET", "/admin/analytics", nil, 403)
	an := data(admin.do("GET", "/admin/analytics?days=14", nil, 200))
	if days, _ := an["days"].([]any); len(days) != 14 {
		t.Fatalf("аналитика: дней %d", len(days))
	}
	if sm, _ := an["summary"].(map[string]any); sm == nil || sm["orders_30"].(float64) < 1 {
		t.Fatalf("аналитика: сводка %v", an["summary"])
	}
	if f, _ := an["driver_funnel"].([]any); len(f) != 5 {
		t.Fatalf("аналитика: воронка %v", an["driver_funnel"])
	}

	// ── проверка документа в админке ──
	customer.do("GET", "/admin/documents", nil, 403)
	admin.do("GET", "/admin/documents?status=bogus", nil, 400)
	raw := admin.do("GET", "/admin/documents?status=pending", nil, 200)
	list, _ := raw["data"].([]any)
	found := false
	for _, it := range list {
		d := it.(map[string]any)
		if d["id"] == docID.String() {
			found = d["driver_name"] == "Проверкин Водитель" && d["doc_type"] == "license"
		}
	}
	if !found {
		t.Fatalf("документ не в очереди: %d шт", len(list))
	}
	admin.do("PATCH", "/admin/documents/"+docID.String(), map[string]string{"status": "approved"}, 400)
	admin.do("PATCH", "/admin/documents/"+uuid.NewString(), map[string]string{"status": "verified"}, 404)
	admin.do("PATCH", "/admin/documents/"+docID.String(), map[string]string{"status": "verified"}, 204)
	m := tg.wait(t, tgBase+2, "Документ проверен")
	if !strings.Contains(m.Text, "«Проверен»") || len(m.Markup.Inline) != 1 ||
		!strings.Contains(m.Markup.Inline[0][0].Text, "Мои документы") ||
		!strings.Contains(m.Markup.Inline[0][0].WebApp.URL, "open=documents") {
		t.Fatalf("сообщение водителю: %+v", m)
	}

	// ── водитель принял → заказчик видит «Проверен» и число рейсов ──
	driver.do("PATCH", "/orders/"+orderID+"/accept", nil, 200)
	customer.do("PATCH", "/orders/"+orderID+"/confirm-driver", nil, 200)
	got := data(customer.do("GET", "/orders/"+orderID, nil, 200))
	drv, _ := got["driver"].(map[string]any)
	if drv == nil || drv["verified"] != true || drv["trips_done"] != float64(0) {
		t.Fatalf("карточка водителя: %v", drv)
	}
	for _, step := range []string{"to-pickup", "arrived", "start", "complete"} {
		driver.do("PATCH", "/orders/"+orderID+"/"+step, nil, 200)
	}
	got = data(customer.do("GET", "/orders/"+orderID, nil, 200))
	if d := got["driver"].(map[string]any); d["trips_done"] != float64(1) {
		t.Fatalf("после рейса trips_done: %v", d["trips_done"])
	}
	// избранное заказчика тоже показывает проверку
	fav := data(customer.do("GET", "/me/favorite-drivers", nil, 200))
	recent, _ := fav["recent"].([]any)
	if len(recent) != 1 || recent[0].(map[string]any)["verified"] != true || recent[0].(map[string]any)["trips_done"] != float64(1) {
		t.Fatalf("избранное: %v", fav)
	}
}
