//go:build integration

package postgres

import (
	"context"
	"math/rand"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestCallTaps(t *testing.T) {
	ctx, db := context.Background(), testDB(t)
	r, now := NewOverviewRepo(db), time.Now()
	cust, drv, other, dp, ord, ad := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	n := rand.Int63n(999_990) // часы идут шагами, номера от времени совпадали
	ph := func(k int64) string { return "+998700" + pad(n+k) }
	exec := func(q string, a ...any) {
		t.Helper()
		if _, err := db.Pool.Exec(ctx, q, a...); err != nil {
			t.Fatal(err)
		}
	}
	for i, u := range []struct {
		id   uuid.UUID
		role string
	}{{cust, "customer"}, {drv, "driver"}, {other, "driver"}} {
		exec(`INSERT INTO users (id, phone, full_name, role, status, region) VALUES ($1, $2, $3, $4, 'active', '')`,
			u.id, ph(int64(i)), "Звонок "+u.id.String()[:6], u.role)
	}
	exec(`INSERT INTO driver_profiles (id, user_id, license_no) VALUES ($1, $2, $3)`, dp, drv, drv.String()[:8])
	exec(`INSERT INTO orders (id, order_number, customer_id, assigned_driver_id, status, from_region, to_region, load_address,
	        unload_address, cargo_description, weight_kg, volume_m3, vehicle_type_req)
	      VALUES ($1, $2, $3, $4, 'completed', 'Ташкент', 'Бухара', 'а', 'б', 'мука', 5000, 20, 'closed')`,
		ord, ord.String()[:6], cust, dp)
	exec(`INSERT INTO board_ads (id, kind, from_region, to_region, cargo_desc, contact_phone, original_text, source_channel, source_link)
	      VALUES ($1, 'cargo', 'Навои', 'Ташкент', 'цемент', $2, 'т', '@test', 'https://t.me/test/1')`, ad, ph(0))

	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(r.SaveOrderCall(ctx, cust, ord, "tma", now))
	must(r.SaveOrderCall(ctx, cust, ord, "tma", now.Add(3*time.Second))) // двойное нажатие
	must(r.SaveOrderCall(ctx, drv, ord, "app", now.Add(time.Second)))
	must(r.SaveOrderCall(ctx, other, ord, "app", now)) // чужая заявка
	must(r.SaveAdCall(ctx, other, ad, "tma", now.Add(2*time.Second)))
	must(r.SaveAdCall(ctx, other, uuid.New(), "tma", now)) // такого объявления нет

	d, err := r.OrderDetail(ctx, ord)
	must(err)
	if len(d.Calls) != 2 || d.Calls[0].Caller.ID != drv.String() || d.Calls[0].Target.ID != cust.String() ||
		d.Calls[1].Caller.ID != cust.String() || d.Calls[1].Target.ID != drv.String() || d.Calls[1].Client != "tma" {
		t.Fatalf("звонки по заявке: %+v", d.Calls)
	}
	p, err := r.Person(ctx, cust)
	must(err)
	// Объявление с номером нашего заказчика тоже относится к нему.
	if len(p.Calls) != 3 || p.Calls[0].Caller.ID != other.String() || p.Calls[0].Link == "" || p.Calls[0].FromRegion != "Навои" {
		t.Fatalf("звонки человека: %+v", p.Calls)
	}
	q := "Звонок " + other.String()[:6]
	for kind, want := range map[string]int64{"": 1, "ads": 1, "orders": 0} {
		list, total, cnt, err := r.CallList(ctx, kind, q, 10, 0, now.Add(time.Minute))
		if err != nil || total != want || int64(len(list)) != want || cnt.Today < 3 || cnt.Week < cnt.Today {
			t.Errorf("список %q: %v total=%d counts=%+v", kind, err, total, cnt)
		}
	}
	// Объявление удалилось с доски — запись о звонке остаётся.
	exec(`DELETE FROM board_ads WHERE id = $1`, ad)
	if _, total, _, _ := r.CallList(ctx, "ads", q, 10, 0, now); total != 1 {
		t.Error("звонок пропал вместе с объявлением")
	}
	// Человек удалил аккаунт — его звонков не остаётся.
	must(NewUserRepo(db).DeleteAccount(ctx, cust))
	if d, _ = r.OrderDetail(ctx, ord); len(d.Calls) != 0 {
		t.Errorf("после удаления аккаунта: %+v", d.Calls)
	}
}

// pad — шесть цифр с нулями впереди.
func pad(n int64) string {
	b := []byte("000000")
	for i := 5; i >= 0; i-- {
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b)
}
