//go:build integration

package postgres

import (
	"context"
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/truck-delivery/platform/internal/domain/entity"
)

// База общая с другими тестами, поэтому проверяем приращения: сняли сводку,
// добавили своих людей и заявки, сняли снова.
func TestOverviewAgainstPostgres(t *testing.T) {
	db := testDB(t)
	ctx := context.Background()
	r := NewOverviewRepo(db)
	now := time.Now()
	before, err := r.Overview(ctx, 30, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(before.Months) != 6 {
		t.Fatalf("месяцев в сводке: %d, нужно 6", len(before.Months))
	}

	from, to := "Ov-"+uuid.NewString()[:6], "Ov-"+uuid.NewString()[:6]
	cust := mkUser(t, db, "customer", "active")
	du := mkUser(t, db, "driver", "active")
	drv := mkDriver(t, db, du)
	done := mkOrder(t, db, cust, from, to, "closed", "completed", 2_000_000, &drv, now.Add(-2*time.Hour))
	stale := mkOrder(t, db, cust, from, to, "closed", "searching", 1_000_000, nil, now.Add(-73*time.Hour))
	mkOrder(t, db, cust, from, to, "closed", "driver_picked", 0, &drv, now.Add(-time.Hour))
	if _, err := db.Pool.Exec(ctx, `INSERT INTO driver_documents (id, driver_id, doc_type, doc_number, status)
		VALUES ($1, $2, 'license', 'OV1', 'verified')`, uuid.New(), drv); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Pool.Exec(ctx, `INSERT INTO support_tickets (id, user_id, subject, message, status)
		VALUES ($1, $2, 'Тест сводки', 'Нет ответа', 'open')`, uuid.New(), cust); err != nil {
		t.Fatal(err)
	}

	after, err := r.Overview(ctx, 30, now)
	if err != nil {
		t.Fatal(err)
	}
	eq := func(name string, got, want int64) {
		t.Helper()
		if got != want {
			t.Errorf("%s: прирост %d, ждали %d", name, got, want)
		}
	}
	a, b := after.Totals, before.Totals
	eq("пользователи", a.Users-b.Users, 2)
	eq("заказчики", a.Customers-b.Customers, 1)
	eq("водители", a.Drivers-b.Drivers, 1)
	eq("водители с проверенными документами", a.VerifiedDrivers-b.VerifiedDrivers, 1)
	eq("заявок всего", a.OrdersTotal-b.OrdersTotal, 3)
	eq("заявок завершено", a.OrdersCompleted-b.OrdersCompleted, 1)
	eq("города с рейсами", a.Cities-b.Cities, 2)
	if d := a.TonsDelivered - b.TonsDelivered; math.Abs(d-18) > 0.001 {
		t.Errorf("тонны: прирост %.3f, ждали 18", d)
	}
	eq("сейчас ищут водителя", after.Now.Searching-before.Now.Searching, 1)
	eq("сейчас ждут подтверждения", after.Now.AwaitingConfirm-before.Now.AwaitingConfirm, 1)
	eq("статус completed", after.Statuses["completed"]-before.Statuses["completed"], 1)
	eq("за период создано", after.Period.OrdersCreated-before.Period.OrdersCreated, 3)
	eq("за период завершено", after.Period.OrdersCompleted-before.Period.OrdersCompleted, 1)
	if d := after.Period.Turnover - before.Period.Turnover; math.Abs(d-2_000_000) > 0.5 {
		t.Errorf("оборот: прирост %.0f, ждали 2000000", d)
	}
	// Заявка трёхдневной давности в первые дни месяца попадает в предыдущий месяц.
	lastTwo := func(o *entity.Overview) int64 { return o.Months[4].Orders + o.Months[5].Orders }
	eq("по месяцам", lastTwo(after)-lastTwo(before), 3)
	cities := func(o *entity.Overview) int64 {
		n := o.CitiesOther
		for _, c := range o.Cities {
			n += c.Orders
		}
		return n
	}
	eq("по городам погрузки", cities(after)-cities(before), 3)
	if len(after.Cities) > 5 {
		t.Errorf("городов в списке %d, должно быть не больше пяти", len(after.Cities))
	}
	eq("зависшие заявки", after.Attention.StaleOrders-before.Attention.StaleOrders, 1)
	if after.Attention.OldestStaleDays < 3 {
		t.Errorf("самая старая зависшая заявка: %d дней, ждали не меньше 3", after.Attention.OldestStaleDays)
	}
	eq("обращения без ответа", after.Attention.OpenTickets-before.Attention.OpenTickets, 1)
	eq("документы на проверке", after.Attention.PendingDocs-before.Attention.PendingDocs, 0)

	// Список заявок: у завершённой видны заказчик, водитель и цена.
	list, total, err := r.AdminOrders(ctx, "completed", "", 100000, 0)
	if err != nil {
		t.Fatal(err)
	}
	if total != after.Statuses["completed"] || int64(len(list)) != total {
		t.Errorf("завершённых в списке %d, всего %d, в сводке %d", len(list), total, after.Statuses["completed"])
	}
	var found *entity.AdminOrder
	for i := range list {
		if list[i].ID == done.String() {
			found = &list[i]
		}
		if list[i].ID == stale.String() {
			t.Errorf("заявка в поиске попала в список завершённых")
		}
	}
	switch {
	case found == nil:
		t.Fatal("завершённой заявки нет в списке")
	case found.Customer == nil || found.Customer.ID != cust.String() || found.Customer.Phone == "":
		t.Errorf("заказчик в заявке: %+v", found.Customer)
	case found.Driver == nil || found.Driver.ID != du.String() || found.Driver.FullName == "":
		t.Errorf("водитель в заявке: %+v", found.Driver)
	case found.TotalCost == nil || *found.TotalCost != 2_000_000:
		t.Errorf("цена в заявке: %v", found.TotalCost)
	case found.FromRegion != from || found.ToRegion != to || found.WeightKg != 18000:
		t.Errorf("маршрут и вес: %s → %s, %v кг", found.FromRegion, found.ToRegion, found.WeightKg)
	}

	waiting, _, err := r.AdminOrders(ctx, "created,searching", "", 100000, 0)
	if err != nil {
		t.Fatal(err)
	}
	ok := false
	for _, o := range waiting {
		if o.ID == stale.String() {
			ok = o.Driver == nil && o.Customer != nil
		}
	}
	if !ok {
		t.Errorf("заявки в поиске нет в списке ожидающих, либо у неё появился водитель")
	}
	if _, all, err := r.AdminOrders(ctx, "", "", 1, 0); err != nil || all != after.Totals.OrdersTotal {
		t.Errorf("без фильтра: всего %d, в сводке %d, ошибка %v", all, after.Totals.OrdersTotal, err)
	}

	// Поиск: по городу в любом регистре, по части телефона с пробелами, и знак % как обычный символ.
	search := func(name, q string, want int64) {
		t.Helper()
		_, n, err := r.AdminOrders(ctx, "", q, 10, 0)
		if err != nil || n != want {
			t.Errorf("поиск %s (%q): нашлось %d, ждали %d, ошибка %v", name, q, n, want, err)
		}
	}
	// У тестовых людей в телефоне случайные буквы, поэтому заказчику ставим
	// свой номер из двенадцати цифр: по нему не найдётся никто другой.
	phone := fmt.Sprintf("+9987%08d", time.Now().UnixNano()%100000000)
	if _, err := db.Pool.Exec(ctx, `UPDATE users SET phone = $1 WHERE id = $2`, phone, cust); err != nil {
		t.Fatal(err)
	}
	search("по городу погрузки", strings.ToUpper(from), 3)
	search("по несуществующему городу", to+"-нет-такого", 0)
	search("по телефону заказчика с пробелами", phone[1:4]+" "+phone[4:6]+" "+phone[6:9]+" "+phone[9:], 3)
	// Общий поиск по людям: наш заказчик находится по номеру, у него три заявки.
	people, err := r.SearchUsers(ctx, phone, 6)
	if err != nil || len(people) != 1 || people[0].ID != cust.String() || people[0].Orders != 3 {
		t.Errorf("поиск человека по телефону: %+v, ошибка %v", people, err)
	}
	if none, err := r.SearchUsers(ctx, "", 6); err != nil || len(none) != 0 {
		t.Errorf("пустой запрос должен ничего не находить: %d, ошибка %v", len(none), err)
	}

	// Лента: не больше десяти событий, новые сверху.
	if n := len(after.Feed); n == 0 || n > 10 {
		t.Errorf("событий в ленте %d, ждали от 1 до 10", n)
	}
	for i := 1; i < len(after.Feed); i++ {
		if after.Feed[i].At.After(after.Feed[i-1].At) {
			t.Errorf("лента не по убыванию времени на строке %d", i)
		}
	}
	if after.Totals.Regions < 0 || after.Totals.Regions > 14 {
		t.Errorf("областей с рейсами %d, должно быть от 0 до 14", after.Totals.Regions)
	}

	// Цели: сохранили, прочитали, обнулили. Факт по числам не сверяем: в первые часы
	// месяца наши заявки остаются в прошлом.
	if err := r.SetGoals(ctx, 40, 25, 30); err != nil {
		t.Fatal(err)
	}
	g, err := r.Goals(ctx, now)
	if err != nil || !g.Set || g.OrdersTarget != 40 || g.TripsTarget != 25 || g.DriversTarget != 30 || g.OrdersFact < 0 || g.DaysLeft < 0 || g.DaysLeft > 30 {
		t.Errorf("цели: %+v, ошибка %v", g, err)
	}
	if err := r.SetGoals(ctx, 0, 0, 0); err != nil {
		t.Fatal(err)
	}
	if g, err := r.Goals(ctx, now); err != nil || g.Set {
		t.Errorf("после обнуления цель должна считаться не заданной: %+v, ошибка %v", g, err)
	}
	search("знак процента не подстановка", "%"+from, 0)
}
