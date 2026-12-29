//go:build integration

package postgres

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/truck-delivery/platform/internal/domain/entity"
)

// База общая с другими тестами, поэтому проверяем приращения: сняли метрики,
// добавили своих пользователей и заявки, сняли снова.
func TestAnalyticsAgainstPostgres(t *testing.T) {
	db := testDB(t)
	ctx := context.Background()
	r := NewAnalyticsRepo(db)
	now := time.Now()
	before, err := r.Analytics(ctx, 30, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(before.Days) != 30 || before.Days[29].Date != now.In(time.FixedZone("UZT", 5*3600)).Format("2006-01-02") {
		t.Fatalf("дни: %d, последний %s", len(before.Days), before.Days[len(before.Days)-1].Date)
	}

	users := NewUserRepo(db)
	reg := "An-" + uuid.NewString()[:6]
	cust := mkUser(t, db, "customer", "active")
	du := mkUser(t, db, "driver", "active")
	drv := mkDriver(t, db, du)
	du2 := mkUser(t, db, "driver", "active") // зарегистрировался и пропал
	_ = du2
	// заходы сегодня (дважды — одна строка)
	for _, id := range []uuid.UUID{cust, du, cust} {
		if err := users.TouchLastSeen(ctx, id, entity.Visit{Source: "app"}); err != nil {
			t.Fatal(err)
		}
	}
	// машина и выход на линию у первого водителя
	if _, err := db.Pool.Exec(ctx, `INSERT INTO vehicles (driver_id, plate_number, type, capacity_kg, volume_m3) VALUES ($1, $2, 'closed', 20000, 80)`,
		drv, "AN"+uuid.NewString()[:8]); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Pool.Exec(ctx, `INSERT INTO geo_snapshots (driver_id, lat, lng) VALUES ($1, 41.3, 69.2)`, drv); err != nil {
		t.Fatal(err)
	}
	// сразу после полуночи "20 минут назад" – это уже вчера, и счёт за сегодня другой
	if l := now.In(time.FixedZone("UZT", 5*3600)); l.Hour() == 0 && l.Minute() <= 20 {
		t.Skip("первые минуты суток")
	}
	// заявка: создана 20 минут назад, принята через 10 минут, завершена
	created := now.Add(-20 * time.Minute)
	o1 := mkOrder(t, db, cust, reg, reg, "closed", "completed", 100, &drv, created)
	log := func(o uuid.UUID, to string, at time.Time) {
		if _, err := db.Pool.Exec(ctx, `INSERT INTO order_status_log (order_id, to_status, changed_at) VALUES ($1,$2,$3)`, o, to, at); err != nil {
			t.Fatal(err)
		}
	}
	log(o1, "driver_picked", created.Add(10*time.Minute))
	log(o1, "completed", now.Add(-time.Minute))
	// вторая — никто не взял
	mkOrder(t, db, cust, reg, reg, "closed", "searching", 100, nil, now.Add(-5*time.Minute))

	after, err := r.Analytics(ctx, 30, now)
	if err != nil {
		t.Fatal(err)
	}
	a, b := after.Days[29], before.Days[29]
	if a.OrdersCreated-b.OrdersCreated != 2 || a.OrdersAccepted-b.OrdersAccepted != 1 || a.OrdersCompleted-b.OrdersCompleted != 1 {
		t.Fatalf("заявки за сегодня: было %+v стало %+v", b, a)
	}
	if a.Registrations-b.Registrations != 3 {
		t.Fatalf("регистрации: %d → %d", b.Registrations, a.Registrations)
	}
	if a.DAU-b.DAU < 2 || a.DAUDrivers-b.DAUDrivers < 1 || a.DAUCustomers-b.DAUCustomers < 1 {
		t.Fatalf("DAU: было %+v стало %+v", b, a)
	}
	if after.Summary.MAU < after.Summary.WAU || after.Summary.WAU < after.Summary.DAUToday || after.Summary.DAUToday < 2 {
		t.Fatalf("DAU/WAU/MAU: %+v", after.Summary)
	}
	for i, k := range []string{"registered", "vehicle", "online", "accepted", "completed"} {
		want := map[string]int{"registered": 2, "vehicle": 1, "online": 1, "accepted": 1, "completed": 1}[k]
		if got := after.DriverFunnel[i].Count - before.DriverFunnel[i].Count; after.DriverFunnel[i].Key != k || got != want {
			t.Fatalf("воронка водителя %s: +%d, ждали +%d", k, got, want)
		}
	}
	for i, want := range []int{1, 1, 1, 1} {
		if got := after.CustomerFunnel[i].Count - before.CustomerFunnel[i].Count; got != want {
			t.Fatalf("воронка заказчика %s: +%d", after.CustomerFunnel[i].Key, got)
		}
	}
	// 10 минут — корзина «5–15 мин», вторая заявка — «не приняли»
	if after.AcceptTime[1].Count-before.AcceptTime[1].Count != 1 || after.AcceptTime[5].Count-before.AcceptTime[5].Count != 1 {
		t.Fatalf("время отклика: было %+v стало %+v", before.AcceptTime, after.AcceptTime)
	}
	if after.Summary.Orders30-before.Summary.Orders30 != 2 || after.Summary.MedianAccept30 < 0 {
		t.Fatalf("сводка: %+v", after.Summary)
	}
}
