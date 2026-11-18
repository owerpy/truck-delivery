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
	// Грузы с доски по маршрутам: только водители, выключатель работает,
	// пустой кузов в объявлении не отсекает подписку с кузовом.
	bd1 := mkUser(t, db, "driver", "active")
	bd2 := mkUser(t, db, "driver", "active")
	bFleet := mkUser(t, db, "fleet_owner", "active")
	for _, u := range []uuid.UUID{bd1, bd2, bFleet} {
		_ = r.CreateRoute(ctx, &entity.RouteSubscription{ID: uuid.New(), UserID: u, FromRegion: tash, ToCountry: "RU",
			VehicleType: "closed", IsActive: true, CreatedAt: now})
	}
	_ = r.SetBoardAlerts(ctx, bd2, false)
	br := NewBoardRepo(db)
	w := 20000.0
	ad := &entity.BoardAd{ID: uuid.New(), Kind: entity.BoardKindCargo, FromCountry: "UZ", FromRegion: tash,
		ToCountry: "RU", ToRegion: "Москва", WeightKg: &w, OriginalText: "тест " + run, SourceChannel: "@test_" + run,
		CreatedAt: time.Now()}
	if err := br.CreateAd(ctx, ad); err != nil {
		t.Fatal(err)
	}
	fresh, err := r.NewBoardCargo(ctx, time.Now().Add(-time.Minute), 2000)
	found := false
	for _, a := range fresh {
		found = found || a.ID == ad.ID
	}
	if err != nil || !found {
		t.Fatalf("NewBoardCargo не вернул свежий груз: %v", err)
	}
	ids, err = r.MatchRouteUsersForAd(ctx, ad, 1000)
	gotAd := map[uuid.UUID]bool{}
	for _, id := range ids {
		gotAd[id] = true
	}
	if err != nil || !gotAd[bd1] || gotAd[bd2] || gotAd[bFleet] {
		t.Fatalf("MatchRouteUsersForAd: водитель %v, выключивший %v, автопарк %v (%v)", gotAd[bd1], gotAd[bd2], gotAd[bFleet], err)
	}
	if e, _ := r.GetEngagement(ctx, bd2); e.BoardAlerts {
		t.Fatal("board_alerts должен быть выключен")
	}

	if err := r.DeleteRoute(ctx, fleetUser, sub.ID); err == nil {
		t.Fatal("удалить чужой маршрут нельзя")
	}
	if err := r.DeleteRoute(ctx, drvUser, sub.ID); err != nil {
		t.Fatal(err)
	}
}

func TestTrustRepoAgainstPostgres(t *testing.T) {
	db := testDB(t)
	ctx := context.Background()
	r := NewEngageRepo(db)
	now := time.Now()
	run := uuid.NewString()[:8]
	reg := "Trust-" + run
	customer := mkUser(t, db, "customer", "active")
	du := mkUser(t, db, "driver", "active")
	drv := mkDriver(t, db, du)

	// Без документов — не проверен, рейсов нет.
	if tr, err := r.DriverTrust(ctx, drv); err != nil || tr.Verified || tr.Trips != 0 {
		t.Fatalf("новый водитель: %+v %v", tr, err)
	}
	addDoc := func(typ, status string, expiry *time.Time) uuid.UUID {
		id := uuid.New()
		if _, err := db.Pool.Exec(ctx, `INSERT INTO driver_documents (id, driver_id, doc_type, doc_number, expiry_date, status)
			VALUES ($1,$2,$3,'N1',$4,$5)`, id, drv, typ, expiry, status); err != nil {
			t.Fatal(err)
		}
		return id
	}
	past := now.AddDate(0, -1, 0)
	addDoc("license", "verified", &past) // просрочены — не считаются
	addDoc("insurance", "verified", nil) // не права — не считаются
	lic := addDoc("license", "pending", nil)
	for i := 0; i < 3; i++ {
		mkOrder(t, db, customer, reg, reg, "closed", "completed", 100, &drv, now)
	}
	mkOrder(t, db, customer, reg, reg, "closed", "cancelled", 100, &drv, now)
	if tr, _ := r.DriverTrust(ctx, drv); tr.Verified || tr.Trips != 3 {
		t.Fatalf("до проверки: %+v", tr)
	}

	// Админка: документ в очереди, принимаем — водитель «Проверен».
	pend, err := r.ListDocuments(ctx, "pending", 500)
	found := false
	for _, d := range pend {
		if d.ID == lic {
			found = d.DriverUserID == du && d.DocType == "license"
		}
	}
	if err != nil || !found {
		t.Fatalf("ListDocuments: %v %v", found, err)
	}
	owner, typ, err := r.SetDocumentStatus(ctx, lic, "verified")
	if err != nil || owner != du || typ != "license" {
		t.Fatalf("SetDocumentStatus: %v %v %v", owner, typ, err)
	}
	if tr, _ := r.DriverTrust(ctx, drv); !tr.Verified {
		t.Fatal("после проверки должен быть «Проверен»")
	}
	if _, _, err := r.SetDocumentStatus(ctx, uuid.New(), "verified"); err == nil {
		t.Fatal("несуществующий документ")
	}

	// Водители на линии: точка посреди океана, чтобы чужие данные не мешали.
	lat, lng := -40.0+float64(now.UnixNano()%1000)/10000, -140.0
	base, _ := r.CountOnlineNear(ctx, lat, lng, 100, 30*time.Minute)
	put := func(d uuid.UUID, la, ln float64, at time.Time) {
		if _, err := db.Pool.Exec(ctx, `INSERT INTO geo_snapshots (driver_id, lat, lng, created_at) VALUES ($1,$2,$3,$4)`,
			d, la, ln, at); err != nil {
			t.Fatal(err)
		}
	}
	put(drv, lat+0.1, lng, now) // ~11 км
	far := mkDriver(t, db, mkUser(t, db, "driver", "active"))
	put(far, lat+3, lng, now) // ~330 км
	stale := mkDriver(t, db, mkUser(t, db, "driver", "active"))
	put(stale, lat, lng, now.Add(-2*time.Hour))
	if n, err := r.CountOnlineNear(ctx, lat, lng, 100, 30*time.Minute); err != nil || n != base+1 {
		t.Fatalf("CountOnlineNear: %d (база %d) %v", n, base, err)
	}

	// Медиана отклика по области: 4, 10, 30 минут → 10.
	for _, m := range []int{4, 10, 30} {
		created := now.Add(-time.Hour)
		oid := mkOrder(t, db, customer, reg, reg, "closed", "completed", 100, &drv, created)
		if _, err := db.Pool.Exec(ctx, `INSERT INTO order_status_log (order_id, from_status, to_status, changed_at)
			VALUES ($1,'searching','driver_picked',$2)`, oid, created.Add(time.Duration(m)*time.Minute)); err != nil {
			t.Fatal(err)
		}
	}
	med, n, err := r.MedianAcceptMinutes(ctx, reg, now.AddDate(0, 0, -30))
	if err != nil || n != 3 || med < 9.9 || med > 10.1 {
		t.Fatalf("MedianAcceptMinutes: %.2f n=%d %v", med, n, err)
	}
	if _, n, _ := r.MedianAcceptMinutes(ctx, "нет-"+run, now.AddDate(0, 0, -30)); n != 0 {
		t.Fatalf("пустая область: n=%d", n)
	}
}
