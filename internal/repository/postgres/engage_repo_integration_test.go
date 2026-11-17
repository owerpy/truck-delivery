//go:build integration

// Проверка SQL удержания на настоящей Postgres:
//
//	TEST_DATABASE_URL=postgres://... go test -tags integration ./internal/repository/postgres/
package postgres

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/truck-delivery/platform/internal/domain/entity"
)

func testDB(t *testing.T) *DB {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL не задан")
	}
	db, err := New(context.Background(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	return db
}

func mkUser(t *testing.T, db *DB, role, status string) uuid.UUID {
	t.Helper()
	id := uuid.New()
	_, err := db.Pool.Exec(context.Background(),
		`INSERT INTO users (id, phone, full_name, role, status) VALUES ($1, $2, $3, $4, $5)`,
		id, "+998"+id.String()[:9], "Тест "+role, role, status)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func mkDriver(t *testing.T, db *DB, userID uuid.UUID) uuid.UUID {
	t.Helper()
	id := uuid.New()
	if _, err := db.Pool.Exec(context.Background(),
		`INSERT INTO driver_profiles (id, user_id, license_no) VALUES ($1, $2, 'AA1')`, id, userID); err != nil {
		t.Fatal(err)
	}
	return id
}

func mkOrder(t *testing.T, db *DB, customer uuid.UUID, from, to, vtype, status string, cost float64, driver *uuid.UUID, created time.Time) uuid.UUID {
	t.Helper()
	id := uuid.New()
	_, err := db.Pool.Exec(context.Background(), `INSERT INTO orders
		(id, customer_id, assigned_driver_id, load_address, unload_address, weight_kg, volume_m3, vehicle_type_req,
		 status, total_cost, from_country, from_region, to_country, to_region, created_at, updated_at)
		VALUES ($1,$2,$3,'a','b',18000,60,$4,$5,$6,'UZ',$7,'UZ',$8,$9,$9)`,
		id, customer, driver, vtype, status, cost, from, to, created)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestEngageRepoAgainstPostgres(t *testing.T) {
	db := testDB(t)
	ctx := context.Background()
	r := NewEngageRepo(db)
	now := time.Now()
	// Свои названия областей на каждый прогон: база общая с e2e и прошлыми
	// запусками, чужие заявки и маршруты не должны попадать в подсчёты.
	run := uuid.NewString()[:8]
	tash, sam := "Ташкент-"+run, "Самарканд-"+run

	customer := mkUser(t, db, "customer", "active")
	drvUser := mkUser(t, db, "driver", "active")
	fleetUser := mkUser(t, db, "fleet_owner", "active")
	blocked := mkUser(t, db, "driver", "blocked")
	drv := mkDriver(t, db, drvUser)

	// маршруты
	sub := &entity.RouteSubscription{ID: uuid.New(), UserID: drvUser, FromRegion: tash, IsActive: true, CreatedAt: now}
	if err := r.CreateRoute(ctx, sub); err != nil {
		t.Fatal(err)
	}
	_ = r.CreateRoute(ctx, &entity.RouteSubscription{ID: uuid.New(), UserID: fleetUser, ToRegion: sam, VehicleType: "closed", IsActive: true, CreatedAt: now})
	_ = r.CreateRoute(ctx, &entity.RouteSubscription{ID: uuid.New(), UserID: blocked, FromRegion: tash, IsActive: true, CreatedAt: now})
	_ = r.CreateRoute(ctx, &entity.RouteSubscription{ID: uuid.New(), UserID: customer, FromRegion: tash, IsActive: true, CreatedAt: now})
	list, err := r.ListRoutes(ctx, drvUser)
	if err != nil || len(list) != 1 || list[0].FromRegion != tash {
		t.Fatalf("ListRoutes: %+v %v", list, err)
	}

	// База общая с другими прогонами (e2e оставляет свои маршруты) — смотрим
	// только на пользователей этого теста.
	ours := map[uuid.UUID]bool{drvUser: true, fleetUser: true, blocked: true, customer: true}
	mine := func(in []uuid.UUID) []uuid.UUID {
		var out []uuid.UUID
		for _, id := range in {
			if ours[id] {
				out = append(out, id)
			}
		}
		return out
	}

	o := &entity.Order{FromCountry: "UZ", FromRegion: tash, ToCountry: "UZ", ToRegion: sam, VehicleTypeReq: "closed"}
	ids, err := r.MatchRouteUsers(ctx, o, customer, 1000)
	ids = mine(ids)
	if err != nil {
		t.Fatal(err)
	}
	got := map[uuid.UUID]bool{}
	for _, id := range ids {
		got[id] = true
	}
	if len(ids) != 2 || !got[drvUser] || !got[fleetUser] {
		t.Fatalf("MatchRouteUsers: ждали водителя и автопарк, без заблокированного и самого заказчика: %v", ids)
	}
	o.VehicleTypeReq = "refrigerator"
	ids, _ = r.MatchRouteUsers(ctx, o, customer, 1000)
	ids = mine(ids)
	if len(ids) != 1 || ids[0] != drvUser {
		t.Fatalf("кузов должен отсекать автопарк с тентом: %v", ids)
	}
	if err := r.SetRouteActive(ctx, drvUser, sub.ID, false); err != nil {
		t.Fatal(err)
	}
	ids, _ = r.MatchRouteUsers(ctx, o, customer, 1000)
	ids = mine(ids)
	if len(ids) != 0 {
		t.Fatal("выключенный маршрут не должен срабатывать")
	}
	if err := r.SetRouteActive(ctx, fleetUser, sub.ID, true); err == nil {
		t.Fatal("чужой маршрут менять нельзя")
	}
	_ = r.SetRouteActive(ctx, drvUser, sub.ID, true)

	// заявки в поиске и сводка
	mkOrder(t, db, customer, tash, "Бухара", "closed", "searching", 5e6, nil, now.Add(-time.Hour))
	mkOrder(t, db, customer, tash, sam, "closed", "searching", 3e6, nil, now.Add(-2*time.Hour))
	mkOrder(t, db, customer, tash, sam, "closed", "searching", 3e6, nil, now.AddDate(0, 0, -10)) // старая
	mkOrder(t, db, customer, "Бухара", tash, "closed", "driver_picked", 3e6, &drv, now)
	n, err := r.CountOpenForUser(ctx, drvUser, now.AddDate(0, 0, -3))
	if err != nil || n != 2 {
		t.Fatalf("CountOpenForUser водителя: %d %v", n, err)
	}
	n, _ = r.CountOpenForUser(ctx, fleetUser, now.AddDate(0, 0, -3))
	if n != 1 {
		t.Fatalf("CountOpenForUser автопарка: %d", n)
	}
	srch, err := r.SearchingOrders(ctx, []string{tash}, 1000)
	ourSearch := 0
	for _, so := range srch {
		if so.CustomerID == customer {
			ourSearch++
		}
	}
	if err != nil || ourSearch != 3 {
		t.Fatalf("SearchingOrders: %d %v", ourSearch, err)
	}
	users, _ := r.UsersWithRoutes(ctx)
	seen := map[uuid.UUID]bool{}
	for _, u := range users {
		seen[u] = true
	}
	if !seen[drvUser] || seen[blocked] {
		t.Fatal("UsersWithRoutes: без заблокированных")
	}

	// заработок
	done := mkOrder(t, db, customer, "Ташкент", "Навои", "closed", "completed", 4.2e6, &drv, now.AddDate(0, 0, -2))
	if _, err := db.Pool.Exec(ctx, `INSERT INTO order_status_log (order_id, from_status, to_status, changed_at)
		VALUES ($1, 'in_progress', 'completed', $2)`, done, now.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	trips, err := r.CompletedTrips(ctx, []uuid.UUID{drv}, now.AddDate(0, 0, -7))
	if err != nil || len(trips) != 1 || trips[0].Amount != 4.2e6 || trips[0].ToRegion != "Навои" {
		t.Fatalf("CompletedTrips: %+v %v", trips, err)
	}
	if d := now.Sub(trips[0].CompletedAt); d < 50*time.Minute || d > 70*time.Minute {
		t.Fatalf("время завершения берётся из журнала статусов: %v", trips[0].CompletedAt)
	}

	// заказчик: заявки, водители, избранное
	rows, err := r.CustomerOrders(ctx, customer, now.AddDate(0, 0, -30))
	if err != nil || len(rows) != 5 {
		t.Fatalf("CustomerOrders: %d %v", len(rows), err)
	}
	worked, _ := r.DriversWorkedWith(ctx, customer)
	if worked[drv] != 1 {
		t.Fatalf("DriversWorkedWith: %v", worked)
	}
	if err := r.AddFavorite(ctx, customer, drv); err != nil {
		t.Fatal(err)
	}
	_ = r.AddFavorite(ctx, customer, drv) // повтор — без ошибки
	favs, _ := r.ListFavorites(ctx, customer)
	fu, _ := r.FavoriteDriverUserIDs(ctx, customer)
	if len(favs) != 1 || favs[0].FullName != "Тест driver" || len(fu) != 1 || fu[0] != drvUser {
		t.Fatalf("избранное: %+v %v", favs, fu)
	}
	_ = r.RemoveFavorite(ctx, customer, drv)
	if favs, _ = r.ListFavorites(ctx, customer); len(favs) != 0 {
		t.Fatal("RemoveFavorite")
	}

	// цель и сводка
	e, _ := r.GetEngagement(ctx, customer)
	if !e.DigestEnabled || e.WeeklyGoalUZS != 0 {
		t.Fatal("по умолчанию: сводка включена, цели нет")
	}
	_ = r.SetWeeklyGoal(ctx, drvUser, 10e6)
	if e, _ = r.GetEngagement(ctx, drvUser); e.WeeklyGoalUZS != 10e6 {
		t.Fatalf("цель: %v", e.WeeklyGoalUZS)
	}
	day := time.Date(2026, 11, 18, 8, 0, 0, 0, time.UTC)
	ok1, _ := r.ClaimDigest(ctx, drvUser, day)
	ok2, _ := r.ClaimDigest(ctx, drvUser, day)
	ok3, _ := r.ClaimDigest(ctx, drvUser, day.AddDate(0, 0, 1))
	if !ok1 || ok2 || !ok3 {
		t.Fatalf("ClaimDigest раз в день: %v %v %v", ok1, ok2, ok3)
	}
	_ = r.SetDigestEnabled(ctx, drvUser, false)
	if ok, _ := r.ClaimDigest(ctx, drvUser, day.AddDate(0, 0, 2)); ok {
		t.Fatal("выключенная сводка не отправляется")
	}
	if err := r.DeleteRoute(ctx, fleetUser, sub.ID); err == nil {
		t.Fatal("удалить чужой маршрут нельзя")
	}
	if err := r.DeleteRoute(ctx, drvUser, sub.ID); err != nil {
		t.Fatal(err)
	}
}
