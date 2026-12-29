//go:build integration

package postgres

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/truck-delivery/platform/internal/domain/entity"
)

// Разделы панели на живой базе: люди с фильтрами, карточки, журнал, правило, команда.
func TestAdminPanelAgainstPostgres(t *testing.T) {
	db := testDB(t)
	ctx := context.Background()
	r := NewOverviewRepo(db)
	now := time.Now()

	cust := mkUser(t, db, "customer", "active")
	du := mkUser(t, db, "driver", "active")
	drv := mkDriver(t, db, du)
	tag := "Пан-" + uuid.NewString()[:8]
	if _, err := db.Pool.Exec(ctx, `UPDATE users SET full_name = $2, region = 'Buxoro viloyati', last_seen_at = NOW() WHERE id = $1`, du, tag); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Pool.Exec(ctx, `INSERT INTO vehicles (id, driver_id, plate_number, model, type, capacity_kg, volume_m3)
		VALUES ($1, $2, $3, 'Isuzu', 'refrigerator', 12000, 40)`, uuid.New(), drv, "T"+uuid.NewString()[:7]); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Pool.Exec(ctx, `INSERT INTO driver_documents (id, driver_id, doc_type, doc_number, status)
		VALUES ($1, $2, 'license', 'PN1', 'pending')`, uuid.New(), drv); err != nil {
		t.Fatal(err)
	}
	done := mkOrder(t, db, cust, "Пан-А", "Пан-Б", "closed", "completed", 1_000_000, &drv, now.Add(-3*time.Hour))
	open := mkOrder(t, db, cust, "Пан-А", "Пан-Б", "closed", "searching", 0, nil, now.Add(-time.Hour))
	num := "PN" + uuid.NewString()[:6]
	if _, err := db.Pool.Exec(ctx, `UPDATE orders SET order_number = $2 WHERE id = $1`, open, num); err != nil {
		t.Fatal(err)
	}

	// Каждый фильтр по отдельности находит нашего водителя, а противоположный — нет.
	find := func(f entity.AdminPeopleFilter) int64 {
		t.Helper()
		f.Q = tag
		_, total, _, err := r.People(ctx, f, 10, 0, now)
		if err != nil {
			t.Fatalf("People(%+v): %v", f, err)
		}
		return total
	}
	hit := []entity.AdminPeopleFilter{{}, {Role: "driver"}, {Status: "active"}, {Docs: "pending"}, {Region: "Бухарская область"},
		{Seen: "today"}, {Seen: "7"}, {Reg: "today"}, {Reg: "7"}, {Body: "refrigerator"}, {Tons: "10-20"}, {Trips: "1-5"}, {Rating: "none"},
		{Role: "hacker"}, {Sort: "; DROP TABLE users"}}
	for _, f := range hit {
		if n := find(f); n != 1 {
			t.Errorf("фильтр %+v: найдено %d, нужно 1", f, n)
		}
	}
	miss := []entity.AdminPeopleFilter{{Role: "customer"}, {Status: "blocked"}, {Docs: "verified"}, {Region: "Ташкент"},
		{Region: "Самаркандская область"}, {Seen: "older"}, {Body: "closed"}, {Tons: "lt5"}, {Trips: "0"}, {Trips: "gt5"}, {Rating: "45"}}
	for _, f := range miss {
		if n := find(f); n != 0 {
			t.Errorf("фильтр %+v: найдено %d, нужно 0", f, n)
		}
	}
	if _, err := db.Pool.Exec(ctx, `UPDATE users SET created_at = $2 WHERE id = $1`, du, now.Add(-26*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if find(entity.AdminPeopleFilter{Reg: "today"}) != 0 || find(entity.AdminPeopleFilter{Reg: "7"}) != 1 {
		t.Error("вчерашняя регистрация: за сегодня её быть не должно, за 7 дней – должна")
	}
	// Ник Telegram: подтягивается к человеку по номеру, ищется с собачкой и без.
	tgr, tgID, nick := NewTelegramRepo(db), now.UnixNano(), "nik_"+uuid.NewString()[:8]
	var duPhone string
	_ = db.Pool.QueryRow(ctx, `SELECT phone FROM users WHERE id = $1`, du).Scan(&duPhone)
	if err := tgr.UpsertContact(ctx, tgID, duPhone); err != nil {
		t.Fatal(err)
	}
	if ids, err := tgr.UsernamesToCheck(ctx, time.Hour, 100000); err != nil || !slices.Contains(ids, tgID) {
		t.Errorf("новый контакт должен ждать сверки ника: %v", err)
	}
	if err := tgr.SaveUsername(ctx, tgID, nick); err != nil {
		t.Fatal(err)
	}
	if ids, _ := tgr.UsernamesToCheck(ctx, time.Hour, 100000); slices.Contains(ids, tgID) {
		t.Error("только что сверенный ник снова в очереди")
	}
	if err := tgr.MarkUsernameChecked(ctx, tgID); err != nil {
		t.Error(err)
	}
	for _, q := range []string{nick, "@" + nick} {
		got, _, _, err := r.People(ctx, entity.AdminPeopleFilter{Q: q}, 10, 0, now)
		if err != nil || len(got) != 1 || got[0].TGUsername != nick || !got[0].TGLinked {
			t.Errorf("поиск по нику %q: %v %+v", q, err, got)
		}
	}
	people, _, roles, err := r.People(ctx, entity.AdminPeopleFilter{Q: tag}, 10, 0, now)
	if err != nil || len(people) != 1 || roles["driver"] != 1 {
		t.Fatalf("список: %v, %d человек, роли %v", err, len(people), roles)
	}
	p := people[0]
	if p.VehicleModel != "Isuzu" || p.VehicleType != "refrigerator" || p.CapacityKg != 12000 || p.Docs != "pending" || p.Trips != 1 {
		t.Errorf("строка списка: %+v", p)
	}

	card, err := r.Person(ctx, du)
	if err != nil || card == nil || len(card.Orders) != 1 || card.Orders[0].ID != done.String() {
		t.Fatalf("карточка водителя: %v %+v", err, card)
	}
	if c, _ := r.Person(ctx, cust); c == nil || len(c.Orders) != 2 || c.Trips != 2 {
		t.Errorf("карточка заказчика: %+v", c)
	}
	if none, err := r.Person(ctx, uuid.New()); err != nil || none != nil {
		t.Errorf("несуществующий человек: %v %+v", err, none)
	}

	od, err := r.OrderDetail(ctx, done)
	if err != nil || od == nil || od.Driver == nil || od.Driver.ID != du.String() || od.Customer == nil || od.Status != "completed" {
		t.Fatalf("карточка заявки: %v %+v", err, od)
	}
	if none, err := r.OrderDetail(ctx, uuid.New()); err != nil || none != nil {
		t.Errorf("несуществующая заявка: %v %+v", err, none)
	}

	// Журнал: запись появляется первой, имя подставляется по номеру записи.
	if err := r.AuditAdd(ctx, cust, "PATCH /api/v1/admin/users/:id/block", du.String(), map[string]any{"reason": "проверка"}); err != nil {
		t.Fatal(err)
	}
	if err := r.AuditAdd(ctx, uuid.Nil, "AUTO stale-cancel", open.String(), map[string]any{"days": 7}); err != nil {
		t.Fatal(err)
	}
	log, total, err := r.AuditList(ctx, "", 5, 0)
	if err != nil || total < 2 || len(log) < 2 {
		t.Fatalf("журнал: %v, всего %d", err, total)
	}
	if log[0].Action != "AUTO stale-cancel" || log[0].ActorID != "" || log[0].TargetLabel != num || log[0].Details["days"] != float64(7) {
		t.Errorf("запись системы: %+v", log[0])
	}
	if log[1].TargetLabel != tag || log[1].Details["reason"] != "проверка" || log[1].ActorID != cust.String() {
		t.Errorf("запись сотрудника: %+v", log[1])
	}
	if users, _, _ := r.AuditList(ctx, "users", 1, 0); len(users) != 1 || users[0].TargetLabel != tag {
		t.Errorf("группа \"пользователи\": %+v", users)
	}
	if orders, _, _ := r.AuditList(ctx, "orders", 1, 0); len(orders) != 1 || orders[0].Action != "AUTO stale-cancel" {
		t.Errorf("группа \"заявки\": %+v", orders)
	}

	// Правило для зависших заявок: по умолчанию выключено, старые заявки находятся по сроку.
	t.Cleanup(func() { _ = r.SetStaleRule(context.Background(), 0) })
	if err := r.SetStaleRule(ctx, 0); err != nil {
		t.Fatal(err)
	}
	if d, err := r.StaleRule(ctx); err != nil || d != 0 {
		t.Fatalf("правило: %d %v", d, err)
	}
	if on, err := r.TrucksRule(ctx); err != nil || on {
		t.Fatalf("показ машин должен быть выключен: %v %v", on, err)
	}
	t.Cleanup(func() { _ = r.SetTrucksRule(context.Background(), false) })
	for _, want := range []bool{true, false, true} {
		if err := r.SetTrucksRule(ctx, want); err != nil {
			t.Fatal(err)
		}
		if on, err := r.TrucksRule(ctx); err != nil || on != want {
			t.Fatalf("показ машин: %v, ждали %v, %v", on, want, err)
		}
	}
	if err := r.SetStaleRule(ctx, 7); err != nil {
		t.Fatal(err)
	}
	if d, _ := r.StaleRule(ctx); d != 7 {
		t.Errorf("правило после записи: %d", d)
	}
	old := mkOrder(t, db, cust, "Пан-А", "Пан-Б", "closed", "searching", 0, nil, now.Add(-8*24*time.Hour))
	// mkOrder ставит updated_at = NOW(): для старой заявки возвращаем и его.
	quiet := func(id uuid.UUID, at time.Time) {
		if _, err := db.Pool.Exec(ctx, `UPDATE orders SET updated_at = $2 WHERE id = $1`, id, at); err != nil {
			t.Fatal(err)
		}
	}
	quiet(old, now.Add(-8*24*time.Hour))
	ids, err := r.StaleToAsk(ctx, 7, now)
	if err != nil {
		t.Fatal(err)
	}
	has := func(id uuid.UUID) bool {
		for _, x := range ids {
			if x == id {
				return true
			}
		}
		return false
	}
	if len(ids) < 200 && (!has(old) || has(open) || has(done)) {
		t.Errorf("зависшие: старая %v, свежая %v, завершённая %v", has(old), has(open), has(done))
	}
	in := func(what string, want bool, list []uuid.UUID, err error) {
		t.Helper()
		ids = list
		if err != nil || len(list) < 200 && has(old) != want {
			t.Errorf("%s: %v, ждали %v (%v)", what, has(old), want, err)
		}
	}
	closing := func(at time.Time) ([]uuid.UUID, error) { return r.StaleToClose(ctx, 7, at) }
	asking := func(at time.Time) ([]uuid.UUID, error) { return r.StaleToAsk(ctx, 7, at) }
	l, e := closing(now)
	in("не спросили – не закрываем", false, l, e)
	if err := r.MarkAsked(ctx, old, now); err != nil {
		t.Fatal(err)
	}
	l, e = asking(now.Add(time.Hour))
	in("второй раз не спрашиваем", false, l, e)
	l, e = closing(now.Add(23 * time.Hour))
	in("сутки ещё не прошли", false, l, e)
	l, e = closing(now.Add(25 * time.Hour))
	in("сутки прошли, ответа нет", true, l, e)
	l, e = closing(now.Add(80 * time.Hour))
	in("вопрос устарел", false, l, e)
	l, e = asking(now.Add(80 * time.Hour))
	in("устаревший вопрос задаём снова", true, l, e)
	repo := NewOrderRepo(db)
	if o, err := repo.GetByID(ctx, old); err != nil || !o.AskStill {
		t.Errorf("заказчику показываем вопрос: %+v %v", o, err)
	}
	if ok, err := r.StillNeeded(ctx, old, "in_progress"); ok || err != nil {
		t.Errorf("чужой статус: %v %v", ok, err)
	}
	if ok, err := r.StillNeeded(ctx, old, "created", "searching"); !ok || err != nil {
		t.Errorf("ответ \"нужна\": %v %v", ok, err)
	}
	if o, _ := repo.GetByID(ctx, old); o == nil || o.AskStill {
		t.Error("после ответа вопроса нет")
	}
	l, e = asking(now.Add(time.Hour))
	in("ответили – срок пошёл заново", false, l, e)
	l, e = asking(now.Add(8 * 24 * time.Hour))
	in("через неделю спросим опять", true, l, e)
	if _, err := db.Pool.Exec(ctx, `UPDATE orders SET scheduled_at = $2 WHERE id = $1`, old, now.Add(30*24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	l, e = asking(now.Add(8 * 24 * time.Hour))
	in("погрузка впереди – не старая", false, l, e)
	if _, err := db.Pool.Exec(ctx, `UPDATE orders SET scheduled_at = NULL, still_at = NULL WHERE id = $1`, old); err != nil {
		t.Fatal(err)
	}
	trip := mkOrder(t, db, cust, "Пан-А", "Пан-Б", "closed", "in_progress", 0, nil, now.Add(-9*24*time.Hour))
	quiet(trip, now.Add(-9*24*time.Hour))
	trips := func(at time.Time) bool {
		list, err := r.TripsToAsk(ctx, 7*24*time.Hour, at)
		if err != nil {
			t.Fatal(err)
		}
		for _, x := range list {
			if x == trip {
				return true
			}
		}
		return false
	}
	if !trips(now) || r.MarkAsked(ctx, trip, now) != nil || trips(now.Add(24*time.Hour)) || !trips(now.Add(8*24*time.Hour)) {
		t.Error("о рейсе без движения спрашиваем раз в неделю")
	}
	counts, err := r.StaleCounts(ctx, now, []int{3, 7, 30})
	if err != nil || counts["3"] < counts["7"] || counts["7"] < counts["30"] || counts["7"] < 1 {
		t.Errorf("счётчики зависших: %v %v", counts, err)
	}
	if f, err := r.SystemFacts(ctx, now); err != nil || f.DBSize == "" || f.StaleDays != 7 {
		t.Errorf("состояние системы: %v %+v", err, f)
	}

	// Команда: пока таблица пуста — каждый администратор владелец.
	if _, err := db.Pool.Exec(ctx, `DELETE FROM admin_staff`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = db.Pool.Exec(context.Background(), `DELETE FROM admin_staff`) })
	owner := mkUser(t, db, "admin", "active")
	if role, on, err := r.StaffRole(ctx, owner); err != nil || on || role != "owner" {
		t.Fatalf("до включения: %q %v %v", role, on, err)
	}
	if err := r.StaffEnable(ctx, owner); err != nil {
		t.Fatal(err)
	}
	if err := r.StaffEnable(ctx, owner); !errors.Is(err, entity.ErrStaffEnabled) {
		t.Errorf("повторное включение: %v", err)
	}
	if role, on, _ := r.StaffRole(ctx, owner); !on || role != "owner" {
		t.Errorf("владелец: %q %v", role, on)
	}
	if role, on, _ := r.StaffRole(ctx, uuid.New()); !on || role != "" {
		t.Errorf("посторонний: %q %v", role, on)
	}
	if _, err := r.StaffAdd(ctx, "12345", "", "operator", "", owner); !errors.Is(err, entity.ErrBadPhone) {
		t.Errorf("плохой номер: %v", err)
	}
	phone := "+99890" + (nonDigits.ReplaceAllString(uuid.NewString(), "") + "0000000")[:7]
	m, err := r.StaffAdd(ctx, phone, "Оператор Тест", "operator", "hash-1", owner)
	if err != nil {
		t.Fatal(err)
	}
	mid := uuid.MustParse(m.ID)
	t.Cleanup(func() { _, _ = db.Pool.Exec(context.Background(), `DELETE FROM users WHERE id = $1`, mid) })
	if role, _, _ := r.StaffRole(ctx, mid); role != "operator" {
		t.Errorf("роль нового сотрудника: %q", role)
	}
	if again, err := r.StaffAdd(ctx, phone, "", "viewer", "hash-2", owner); err != nil || again.ID != m.ID {
		t.Errorf("повторное добавление того же номера: %v %+v", err, again)
	}
	if l, err := r.StaffLogin(ctx, phone); err != nil || !l.Enabled || l.Role != "viewer" || l.Hash != "hash-2" {
		t.Errorf("пароль нового сотрудника: %+v %v", l, err)
	}
	if err := r.StaffSetPassword(ctx, mid, "hash-3"); err != nil {
		t.Error(err)
	}
	if l, _ := r.StaffLogin(ctx, phone); l.Hash != "hash-3" {
		t.Errorf("после смены пароля: %+v", l)
	}
	if err := r.StaffSetPassword(ctx, uuid.New(), "x"); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("пароль постороннему: %v", err)
	}
	if l, err := r.StaffLogin(ctx, "+998000000000"); err != nil || !l.Enabled || l.Role != "" || l.Hash != "" {
		t.Errorf("чужой номер: %+v %v", l, err)
	}
	if err := r.StaffSetRole(ctx, owner, "viewer"); !errors.Is(err, entity.ErrLastOwner) {
		t.Errorf("понижение последнего владельца: %v", err)
	}
	if err := r.StaffRemove(ctx, owner); !errors.Is(err, entity.ErrLastOwner) {
		t.Errorf("удаление последнего владельца: %v", err)
	}
	if err := r.StaffSetRole(ctx, mid, "admin"); err != nil {
		t.Fatal(err)
	}
	list, err := r.StaffList(ctx)
	if err != nil || len(list) < 2 || list[0].StaffRole != "owner" {
		t.Errorf("список команды: %v, первый %+v", err, list)
	}
	if err := r.StaffRemove(ctx, mid); err != nil {
		t.Fatal(err)
	}
	var status string
	_ = db.Pool.QueryRow(ctx, `SELECT status::text FROM users WHERE id = $1`, mid).Scan(&status)
	if role, _, _ := r.StaffRole(ctx, mid); role != "" || status != "blocked" {
		t.Errorf("после удаления: роль %q, статус %q", role, status)
	}
}
