package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/truck-delivery/platform/internal/domain/entity"
)

// OverviewRepo — сводка для первого экрана панели и список заявок с людьми.
// Только чтение.
type OverviewRepo struct{ db *DB }

func NewOverviewRepo(db *DB) *OverviewRepo { return &OverviewRepo{db: db} }

// UzRegions — области Узбекистана так, как их хранит приложение в заявках.
var UzRegions = []string{"Ташкент", "Ташкентская область", "Самарканд", "Бухара", "Андижан", "Фергана", "Наманган",
	"Кашкадарья", "Сурхандарья", "Хорезм", "Навои", "Джизак", "Сырдарья", "Каракалпакстан"}

// Заявка ждёт водителя, пока она создана или в поиске.
const waitingStatuses = `('created','searching')`

// Overview собирает сводку. days — длина периода для сравнения (7..365).
func (r *OverviewRepo) Overview(ctx context.Context, days int, now time.Time) (*entity.Overview, error) {
	if days < 1 {
		days = 30
	}
	if days > 365 {
		days = 365
	}
	loc, err := time.LoadLocation("Asia/Tashkent")
	if err != nil {
		loc = time.FixedZone("UZT", 5*3600)
	}
	local := now.In(loc)
	today := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, loc)
	from := today.AddDate(0, 0, -(days - 1))
	prev := from.AddDate(0, 0, -days)
	pool := r.db.Pool
	out := &entity.Overview{Statuses: map[string]int64{}}
	out.Period.Days = days

	t := &out.Totals
	if err := pool.QueryRow(ctx, `
		SELECT COUNT(*) FILTER (WHERE role::text <> 'admin'),
		       COUNT(*) FILTER (WHERE role::text = 'customer'),
		       COUNT(*) FILTER (WHERE role::text = 'driver'),
		       COUNT(*) FILTER (WHERE role::text = 'fleet_owner'),
		       COUNT(*) FILTER (WHERE status::text = 'blocked')
		FROM users WHERE deleted_at IS NULL`).
		Scan(&t.Users, &t.Customers, &t.Drivers, &t.FleetOwners, &t.Blocked); err != nil {
		return nil, err
	}
	if err := pool.QueryRow(ctx,
		`SELECT COUNT(DISTINCT driver_id) FROM driver_documents WHERE status = 'verified'`).
		Scan(&t.VerifiedDrivers); err != nil {
		return nil, err
	}
	if err := pool.QueryRow(ctx, `
		SELECT COUNT(*),
		       COUNT(*) FILTER (WHERE status = 'completed'),
		       (COALESCE(SUM(weight_kg) FILTER (WHERE status = 'completed'), 0) / 1000.0)::float8
		FROM orders`).
		Scan(&t.OrdersTotal, &t.OrdersCompleted, &t.TonsDelivered); err != nil {
		return nil, err
	}
	if err := pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM (
			SELECT from_region AS c FROM orders WHERE status = 'completed' AND from_region <> ''
			UNION
			SELECT to_region FROM orders WHERE status = 'completed' AND to_region <> ''
		) x`).Scan(&t.Cities); err != nil {
		return nil, err
	}

	rows, err := pool.Query(ctx, `SELECT status::text, COUNT(*) FROM orders GROUP BY 1`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var s string
		var n int64
		if err := rows.Scan(&s, &n); err != nil {
			rows.Close()
			return nil, err
		}
		out.Statuses[s] = n
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out.Now.Searching = out.Statuses["created"] + out.Statuses["searching"]
	out.Now.AwaitingConfirm = out.Statuses["driver_picked"]
	out.Now.OnTheWay = out.Statuses["to_pickup"] + out.Statuses["arrived_pickup"] +
		out.Statuses["loading"] + out.Statuses["in_progress"]

	p := &out.Period
	if err := pool.QueryRow(ctx, `
		SELECT COUNT(*) FILTER (WHERE created_at >= $1),
		       COUNT(*) FILTER (WHERE created_at >= $2 AND created_at < $1),
		       COUNT(*) FILTER (WHERE status = 'completed' AND updated_at >= $1),
		       COUNT(*) FILTER (WHERE status = 'completed' AND updated_at >= $2 AND updated_at < $1),
		       COALESCE(SUM(COALESCE(offered_price, total_cost, 0)) FILTER (WHERE status = 'completed' AND updated_at >= $1), 0)::float8,
		       COALESCE(SUM(COALESCE(offered_price, total_cost, 0)) FILTER (WHERE status = 'completed' AND updated_at >= $2 AND updated_at < $1), 0)::float8
		FROM orders WHERE created_at >= $2 OR updated_at >= $2`, from, prev).
		Scan(&p.OrdersCreated, &p.OrdersCreatedPrev, &p.OrdersCompleted, &p.OrdersCompletedPrev,
			&p.Turnover, &p.TurnoverPrev); err != nil {
		return nil, err
	}
	if err := pool.QueryRow(ctx, `
		SELECT COUNT(DISTINCT user_id) FILTER (WHERE day >= $1::date),
		       COUNT(DISTINCT user_id) FILTER (WHERE day < $1::date)
		FROM user_activity_days WHERE day >= $2::date`,
		from.Format("2006-01-02"), prev.Format("2006-01-02")).
		Scan(&p.ActiveUsers, &p.ActiveUsersPrev); err != nil {
		return nil, err
	}

	// Шесть месяцев, включая текущий. Месяцы без заявок остаются нулями.
	firstMonth := time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, loc).AddDate(0, -5, 0)
	idx := map[string]int{}
	for m := firstMonth; !m.After(today); m = m.AddDate(0, 1, 0) {
		k := m.Format("2006-01")
		idx[k] = len(out.Months)
		out.Months = append(out.Months, entity.OverviewMonth{Month: k})
	}
	rows, err = pool.Query(ctx, `
		SELECT to_char(date_trunc('month', created_at AT TIME ZONE 'Asia/Tashkent'), 'YYYY-MM'),
		       COUNT(*), COUNT(*) FILTER (WHERE status = 'completed')
		FROM orders WHERE created_at >= $1 GROUP BY 1`, firstMonth)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var k string
		var n, c int64
		if err := rows.Scan(&k, &n, &c); err != nil {
			rows.Close()
			return nil, err
		}
		if i, ok := idx[k]; ok {
			out.Months[i].Orders, out.Months[i].Completed = n, c
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// Откуда везут: пять городов погрузки с наибольшим числом заявок, остальные суммой.
	out.Cities = []entity.OverviewCity{}
	rows, err = pool.Query(ctx, `
		SELECT from_region, COUNT(*) FROM orders WHERE from_region <> ''
		GROUP BY 1 ORDER BY 2 DESC, 1`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var c entity.OverviewCity
		if err := rows.Scan(&c.Name, &c.Orders); err != nil {
			rows.Close()
			return nil, err
		}
		if len(out.Cities) < 5 {
			out.Cities = append(out.Cities, c)
		} else {
			out.CitiesOther += c.Orders
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	a := &out.Attention
	age := func(q string, n *int64, v *int) error {
		var f float64
		if err := pool.QueryRow(ctx, q).Scan(n, &f); err != nil {
			return err
		}
		*v = int(f)
		return nil
	}
	if err := age(`SELECT COUNT(*), COALESCE(EXTRACT(EPOCH FROM (NOW() - MIN(created_at))) / 86400, 0)::float8
		FROM orders WHERE status IN `+waitingStatuses+` AND created_at < NOW() - INTERVAL '1 day'`,
		&a.StaleOrders, &a.OldestStaleDays); err != nil {
		return nil, err
	}
	if err := age(`SELECT COUNT(*), COALESCE(EXTRACT(EPOCH FROM (NOW() - MIN(`+quietSince+`))) / 86400, 0)::float8
		FROM orders WHERE status = 'in_progress' AND `+quietSince+` < NOW() - INTERVAL '7 days'`,
		&a.QuietTrips, &a.OldestQuietDays); err != nil {
		return nil, err
	}
	if err := age(`SELECT COUNT(*), COALESCE(EXTRACT(EPOCH FROM (NOW() - MIN(created_at))) / 86400, 0)::float8
		FROM driver_documents WHERE status = 'pending'`, &a.PendingDocs, &a.OldestDocDays); err != nil {
		return nil, err
	}
	if err := age(`SELECT COUNT(*), COALESCE(EXTRACT(EPOCH FROM (NOW() - MIN(created_at))) / 3600, 0)::float8
		FROM support_tickets WHERE status = 'open'`, &a.OpenTickets, &a.OldestTicketHours); err != nil {
		return nil, err
	}
	if err := age(`SELECT COUNT(*), COALESCE(EXTRACT(EPOCH FROM (NOW() - MIN(created_at))) / 86400, 0)::float8
		FROM account_deletion_requests WHERE status = 'new'`, &a.DeletionRequests, &a.OldestDeletionDays); err != nil {
		return nil, err
	}

	if err := pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM (
			SELECT from_region AS c FROM orders WHERE status = 'completed' AND from_country = 'UZ' AND from_region = ANY($1)
			UNION
			SELECT to_region FROM orders WHERE status = 'completed' AND to_country = 'UZ' AND to_region = ANY($1)
		) x`, UzRegions).Scan(&t.Regions); err != nil {
		return nil, err
	}
	if err := r.mapData(ctx, out); err != nil {
		return nil, err
	}
	if err := r.feed(ctx, out); err != nil {
		return nil, err
	}
	g, err := r.Goals(ctx, now)
	if err != nil {
		return nil, err
	}
	out.Goals = *g

	out.Routes = []entity.OverviewRoute{}
	rows, err = pool.Query(ctx, `
		SELECT from_region, to_region, COUNT(*), COUNT(*) FILTER (WHERE status = 'completed'),
		       COALESCE(AVG(COALESCE(offered_price, total_cost)) FILTER (WHERE COALESCE(offered_price, total_cost) > 0), 0)::float8
		FROM orders WHERE from_region <> '' AND to_region <> ''
		GROUP BY 1, 2 ORDER BY 3 DESC, 1, 2 LIMIT 5`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var rt entity.OverviewRoute
		if err := rows.Scan(&rt.From, &rt.To, &rt.Orders, &rt.Completed, &rt.AvgPrice); err != nil {
			return nil, err
		}
		out.Routes = append(out.Routes, rt)
	}
	return out, rows.Err()
}

// mapData — заявки по областям погрузки и самые частые маршруты внутри страны.
func (r *OverviewRepo) mapData(ctx context.Context, out *entity.Overview) error {
	out.MapRegions, out.MapRoutes = []entity.OverviewCity{}, []entity.OverviewRoute{}
	rows, err := r.db.Pool.Query(ctx, `
		SELECT from_region, COUNT(*) FROM orders
		WHERE from_country = 'UZ' AND from_region = ANY($1) GROUP BY 1 ORDER BY 2 DESC, 1`, UzRegions)
	if err != nil {
		return err
	}
	for rows.Next() {
		var c entity.OverviewCity
		if err := rows.Scan(&c.Name, &c.Orders); err != nil {
			rows.Close()
			return err
		}
		out.MapRegions = append(out.MapRegions, c)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	rows, err = r.db.Pool.Query(ctx, `
		SELECT from_region, to_region, COUNT(*), COUNT(*) FILTER (WHERE status = 'completed')
		FROM orders
		WHERE from_country = 'UZ' AND to_country = 'UZ' AND from_region = ANY($1) AND to_region = ANY($1)
		  AND from_region <> to_region
		GROUP BY 1, 2 ORDER BY 3 DESC, 1, 2 LIMIT 6`, UzRegions)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var rt entity.OverviewRoute
		if err := rows.Scan(&rt.From, &rt.To, &rt.Orders, &rt.Completed); err != nil {
			return err
		}
		out.MapRoutes = append(out.MapRoutes, rt)
	}
	return rows.Err()
}

// feed — десять последних событий за месяц: заявки, новые люди, обращения.
func (r *OverviewRepo) feed(ctx context.Context, out *entity.Overview) error {
	out.Feed = []entity.OverviewEvent{}
	rows, err := r.db.Pool.Query(ctx, `
		SELECT kind, at, order_number, from_region, to_region, name, txt FROM (
			SELECT 'order_created' AS kind, o.created_at AS at, COALESCE(o.order_number, '') AS order_number,
			       o.from_region, o.to_region, '' AS name, '' AS txt
			FROM orders o WHERE o.created_at > NOW() - INTERVAL '30 days'
			UNION ALL
			SELECT 'order_' || l.to_status::text, l.changed_at, COALESCE(o.order_number, ''), o.from_region, o.to_region, '', ''
			FROM order_status_log l JOIN orders o ON o.id = l.order_id
			WHERE l.to_status::text IN ('driver_picked', 'in_progress', 'completed', 'cancelled')
			  AND l.changed_at > NOW() - INTERVAL '30 days'
			UNION ALL
			SELECT 'user_' || u.role::text, u.created_at, '', '', '', u.full_name, ''
			FROM users u
			WHERE u.role::text IN ('driver', 'customer', 'fleet_owner') AND u.deleted_at IS NULL
			  AND u.created_at > NOW() - INTERVAL '30 days'
			UNION ALL
			SELECT 'ticket', t.created_at, '', '', '', '', t.subject
			FROM support_tickets t WHERE t.created_at > NOW() - INTERVAL '30 days'
		) e ORDER BY at DESC LIMIT 10`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var e entity.OverviewEvent
		if err := rows.Scan(&e.Kind, &e.At, &e.OrderNumber, &e.From, &e.To, &e.Name, &e.Text); err != nil {
			return err
		}
		out.Feed = append(out.Feed, e)
	}
	return rows.Err()
}

type goalsValue struct {
	Orders  int64 `json:"orders"`
	Trips   int64 `json:"trips"`
	Drivers int64 `json:"drivers"`
}

// Goals — цели на текущий месяц (по Ташкенту) и сколько уже сделано.
func (r *OverviewRepo) Goals(ctx context.Context, now time.Time) (*entity.OverviewGoals, error) {
	loc, err := time.LoadLocation("Asia/Tashkent")
	if err != nil {
		loc = time.FixedZone("UZT", 5*3600)
	}
	local := now.In(loc)
	monthStart := time.Date(local.Year(), local.Month(), 1, 0, 0, 0, 0, loc)
	g := &entity.OverviewGoals{DaysLeft: monthStart.AddDate(0, 1, -1).Day() - local.Day()}
	var raw []byte
	err = r.db.Pool.QueryRow(ctx, `SELECT value FROM admin_settings WHERE key = 'goals'`).Scan(&raw)
	if err == nil {
		var v goalsValue
		if json.Unmarshal(raw, &v) == nil && (v.Orders > 0 || v.Trips > 0 || v.Drivers > 0) {
			g.Set, g.OrdersTarget, g.TripsTarget, g.DriversTarget = true, v.Orders, v.Trips, v.Drivers
		}
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	if err := r.db.Pool.QueryRow(ctx, `
		SELECT (SELECT COUNT(*) FROM orders WHERE created_at >= $1),
		       (SELECT COUNT(*) FROM orders WHERE status = 'completed' AND updated_at >= $1),
		       (SELECT COUNT(*) FROM users WHERE role::text = 'driver' AND deleted_at IS NULL AND created_at >= $1)`,
		monthStart).Scan(&g.OrdersFact, &g.TripsFact, &g.DriversFact); err != nil {
		return nil, err
	}
	return g, nil
}

// SetGoals сохраняет цели на месяц. Нули означают «цель не задана».
func (r *OverviewRepo) SetGoals(ctx context.Context, orders, trips, drivers int64) error {
	raw, err := json.Marshal(goalsValue{Orders: orders, Trips: trips, Drivers: drivers})
	if err != nil {
		return err
	}
	_, err = r.db.Pool.Exec(ctx, `
		INSERT INTO admin_settings (key, value, updated_at) VALUES ('goals', $1, NOW())
		ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, updated_at = NOW()`, raw)
	return err
}

// SearchUsers — люди по имени или телефону, недавно заходившие сверху.
func (r *OverviewRepo) SearchUsers(ctx context.Context, q string, limit int) ([]entity.AdminSearchUser, error) {
	like, phone := likePattern(q), phonePattern(q)
	out := []entity.AdminSearchUser{}
	if like == "" {
		return out, nil
	}
	rows, err := r.db.Pool.Query(ctx, `
		SELECT u.id::text, COALESCE(u.full_name, ''), u.phone, u.role::text, COALESCE(u.region, ''), u.status::text,
		       u.created_at, u.last_seen_at,
		       (SELECT COUNT(*) FROM orders o WHERE o.customer_id = u.id
		           OR o.assigned_driver_id IN (SELECT dp.id FROM driver_profiles dp WHERE dp.user_id = u.id))
		FROM users u
		WHERE u.deleted_at IS NULL AND u.role::text <> 'admin'
		  AND (u.full_name ILIKE $1 OR ($2 <> '' AND regexp_replace(u.phone, '\D', '', 'g') LIKE $2))
		ORDER BY u.last_seen_at DESC NULLS LAST, u.created_at DESC LIMIT $3`, like, phone, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var u entity.AdminSearchUser
		if err := rows.Scan(&u.ID, &u.FullName, &u.Phone, &u.Role, &u.Region, &u.Status, &u.CreatedAt, &u.LastSeenAt, &u.Orders); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// Откуда берётся строка списка заявок и по каким полям идёт поиск.
const adminOrdersFrom = `
		FROM orders o
		LEFT JOIN users cu ON cu.id = o.customer_id
		LEFT JOIN driver_profiles dp ON dp.id = o.assigned_driver_id
		LEFT JOIN users du ON du.id = dp.user_id
		WHERE ($1 = '' OR o.status::text = ANY(string_to_array($1, ',')))
		  AND ($2 = '' OR o.order_number ILIKE $2 OR o.from_region ILIKE $2 OR o.to_region ILIKE $2
		       OR o.cargo_description ILIKE $2 OR cu.full_name ILIKE $2 OR du.full_name ILIKE $2
		       OR ($3 <> '' AND (regexp_replace(COALESCE(cu.phone, ''), '\D', '', 'g') LIKE $3
		                      OR regexp_replace(COALESCE(du.phone, ''), '\D', '', 'g') LIKE $3)))`

// likePattern превращает то, что набрал человек, в шаблон «содержит»:
// знаки % и _ ищутся как обычные символы.
func likePattern(q string) string {
	q = strings.TrimSpace(q)
	if q == "" {
		return ""
	}
	return "%" + strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(q) + "%"
}

// phonePattern — цифры из запроса, чтобы «90 000 01 01» находило +998900000101.
// По телефону ищем, только если набрано похожее на телефон: цифры, пробелы,
// плюс, скобки, дефис. Иначе номер заявки вроде X8J7F9 находил бы всех, у
// кого в телефоне есть 879. Короче трёх цифр тоже не ищем: совпадёт почти со всеми.
func phonePattern(q string) string {
	var b strings.Builder
	for _, r := range strings.TrimSpace(q) {
		switch {
		case r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == ' ' || r == '+' || r == '-' || r == '(' || r == ')':
		default:
			return ""
		}
	}
	if b.Len() < 3 {
		return ""
	}
	return "%" + b.String() + "%"
}

// AdminOrders — заявки для панели, новые сверху, вместе с заказчиком и
// водителем. statuses — через запятую, пусто означает все. q — поиск по
// номеру, городам, грузу, именам и телефонам.
func (r *OverviewRepo) AdminOrders(ctx context.Context, statuses, q string, limit, offset int) ([]entity.AdminOrder, int64, error) {
	statuses = strings.TrimSpace(statuses)
	like, phone := likePattern(q), phonePattern(q)
	var total int64
	if err := r.db.Pool.QueryRow(ctx, `SELECT COUNT(*)`+adminOrdersFrom, statuses, like, phone).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := r.db.Pool.Query(ctx, `
		SELECT o.id::text, COALESCE(o.order_number, ''), o.status::text, o.confirm_state,
		       o.from_region, o.to_region, o.from_country, o.to_country,
		       COALESCE(o.cargo_description, ''), COALESCE(o.weight_kg, 0)::float8, o.vehicle_type_req::text,
		       o.total_cost::float8, o.offered_price::float8, o.created_at, o.scheduled_at,
		       o.customer_id::text, o.assigned_driver_id::text,
		       COALESCE(cu.full_name, ''), COALESCE(cu.phone, ''),
		       COALESCE(du.id::text, ''), COALESCE(du.full_name, ''), COALESCE(du.phone, '')`+adminOrdersFrom+`
		ORDER BY o.created_at DESC LIMIT $4 OFFSET $5`, statuses, like, phone, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []entity.AdminOrder{}
	for rows.Next() {
		var o entity.AdminOrder
		var cu, du entity.AdminOrderParty
		if err := rows.Scan(&o.ID, &o.OrderNumber, &o.Status, &o.ConfirmState,
			&o.FromRegion, &o.ToRegion, &o.FromCountry, &o.ToCountry,
			&o.CargoDescription, &o.WeightKg, &o.VehicleType,
			&o.TotalCost, &o.OfferedPrice, &o.CreatedAt, &o.ScheduledAt,
			&o.CustomerID, &o.AssignedDriverID,
			&cu.FullName, &cu.Phone, &du.ID, &du.FullName, &du.Phone); err != nil {
			return nil, 0, err
		}
		cu.ID = o.CustomerID
		if cu.FullName != "" || cu.Phone != "" {
			o.Customer = &cu
		}
		if du.ID != "" {
			o.Driver = &du
		}
		out = append(out, o)
	}
	return out, total, rows.Err()
}
