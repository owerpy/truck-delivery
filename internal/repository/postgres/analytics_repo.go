package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/truck-delivery/platform/internal/domain/entity"
)

// AnalyticsRepo — продуктовые метрики: активность по дням, заявки, время
// отклика, воронки регистрации. Только чтение, для админки.
type AnalyticsRepo struct{ db *DB }

func NewAnalyticsRepo(db *DB) *AnalyticsRepo { return &AnalyticsRepo{db: db} }

const tzDay = `AT TIME ZONE 'Asia/Tashkent')::date`

// Analytics — метрики за последние days дней, включая сегодня (по Ташкенту).
func (r *AnalyticsRepo) Analytics(ctx context.Context, days int, now time.Time) (*entity.Analytics, error) {
	if days < 7 {
		days = 7
	}
	if days > 180 {
		days = 180
	}
	loc, err := time.LoadLocation("Asia/Tashkent")
	if err != nil {
		loc = time.FixedZone("UZT", 5*3600)
	}
	today := now.In(loc)
	today = time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, loc)
	from := today.AddDate(0, 0, -(days - 1))
	since := from.Add(-24 * time.Hour) // запас на сдвиг часового пояса; лишнее отсечёт группировка

	out := &entity.Analytics{}
	idx := map[string]int{}
	for d := from; !d.After(today); d = d.AddDate(0, 0, 1) {
		k := d.Format("2006-01-02")
		idx[k] = len(out.Days)
		out.Days = append(out.Days, entity.AnalyticsDay{Date: k})
	}
	day := func(t time.Time) (int, bool) { i, ok := idx[t.Format("2006-01-02")]; return i, ok }
	pool := r.db.Pool

	// Активные по дням.
	rows, err := pool.Query(ctx, `SELECT a.day, COUNT(*),
			COUNT(*) FILTER (WHERE u.role = 'driver'), COUNT(*) FILTER (WHERE u.role = 'customer')
		FROM user_activity_days a JOIN users u ON u.id = a.user_id
		WHERE a.day BETWEEN $1::date AND $2::date GROUP BY a.day`, ds(from), ds(today))
	if err != nil {
		return nil, fmt.Errorf("analytics dau: %w", err)
	}
	for rows.Next() {
		var d time.Time
		var n, nd, nc int
		if err := rows.Scan(&d, &n, &nd, &nc); err != nil {
			rows.Close()
			return nil, err
		}
		if i, ok := day(d); ok {
			out.Days[i].DAU, out.Days[i].DAUDrivers, out.Days[i].DAUCustomers = n, nd, nc
		}
	}
	rows.Close()

	// Заявки, принятые и завершённые, регистрации — по дням.
	series := []struct {
		q   string
		set func(*entity.AnalyticsDay, int)
	}{
		{`SELECT (created_at ` + tzDay + `, COUNT(*) FROM orders WHERE created_at >= $1 GROUP BY 1`,
			func(a *entity.AnalyticsDay, n int) { a.OrdersCreated = n }},
		{`SELECT (changed_at ` + tzDay + `, COUNT(DISTINCT order_id) FROM order_status_log
			WHERE changed_at >= $1 AND to_status = 'driver_picked' GROUP BY 1`,
			func(a *entity.AnalyticsDay, n int) { a.OrdersAccepted = n }},
		{`SELECT (changed_at ` + tzDay + `, COUNT(DISTINCT order_id) FROM order_status_log
			WHERE changed_at >= $1 AND to_status = 'completed' GROUP BY 1`,
			func(a *entity.AnalyticsDay, n int) { a.OrdersCompleted = n }},
		{`SELECT (created_at ` + tzDay + `, COUNT(*) FROM users
			WHERE created_at >= $1 AND role IN ('driver','customer','fleet_owner') GROUP BY 1`,
			func(a *entity.AnalyticsDay, n int) { a.Registrations = n }},
	}
	for _, s := range series {
		rows, err := pool.Query(ctx, s.q, since)
		if err != nil {
			return nil, fmt.Errorf("analytics series: %w", err)
		}
		for rows.Next() {
			var d time.Time
			var n int
			if err := rows.Scan(&d, &n); err != nil {
				rows.Close()
				return nil, err
			}
			if i, ok := day(d); ok {
				s.set(&out.Days[i], n)
			}
		}
		rows.Close()
	}

	// Сводка.
	sm := &out.Summary
	if err := pool.QueryRow(ctx, `SELECT
			COUNT(DISTINCT user_id) FILTER (WHERE day = $1::date),
			COUNT(DISTINCT user_id) FILTER (WHERE day > $1::date - 7),
			COUNT(DISTINCT user_id) FILTER (WHERE day > $1::date - 30)
		FROM user_activity_days WHERE day > $1::date - 30`, ds(today)).Scan(&sm.DAUToday, &sm.WAU, &sm.MAU); err != nil {
		return nil, fmt.Errorf("analytics wau: %w", err)
	}
	var dau7, orders7 int
	for i := len(out.Days) - 7; i < len(out.Days); i++ {
		dau7 += out.Days[i].DAU
		orders7 += out.Days[i].OrdersCreated
	}
	if sm.MAU > 0 {
		sm.Stickiness = round1(float64(dau7) / 7 / float64(sm.MAU) * 100)
	}
	sm.OrdersPerDay7 = round1(float64(orders7) / 7)

	median := func(sinceT time.Time) (float64, error) {
		var m *float64
		err := pool.QueryRow(ctx, `SELECT percentile_cont(0.5) WITHIN GROUP (ORDER BY GREATEST(0, EXTRACT(EPOCH FROM (l.t - o.created_at)) / 60))
			FROM orders o JOIN LATERAL (SELECT MIN(changed_at) t FROM order_status_log s
				WHERE s.order_id = o.id AND s.to_status = 'driver_picked') l ON l.t IS NOT NULL
			WHERE o.created_at >= $1`, sinceT).Scan(&m)
		if err != nil || m == nil {
			return 0, err
		}
		return round1(*m), nil
	}
	if sm.MedianAcceptMin7, err = median(today.AddDate(0, 0, -6)); err != nil {
		return nil, err
	}
	month := today.AddDate(0, 0, -29)
	if sm.MedianAccept30, err = median(month); err != nil {
		return nil, err
	}
	var accepted, completed int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*),
			COUNT(*) FILTER (WHERE EXISTS (SELECT 1 FROM order_status_log s WHERE s.order_id = o.id AND s.to_status = 'driver_picked')),
			COUNT(*) FILTER (WHERE o.status = 'completed')
		FROM orders o WHERE o.created_at >= $1`, month).Scan(&sm.Orders30, &accepted, &completed); err != nil {
		return nil, fmt.Errorf("analytics rates: %w", err)
	}
	if sm.Orders30 > 0 {
		sm.AcceptRate30 = round1(float64(accepted) / float64(sm.Orders30) * 100)
		sm.CompleteRate30 = round1(float64(completed) / float64(sm.Orders30) * 100)
	}
	var cohort, returned int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*),
			COUNT(*) FILTER (WHERE EXISTS (SELECT 1 FROM user_activity_days a WHERE a.user_id = u.id AND a.day > $1::date - 7))
		FROM users u WHERE u.deleted_at IS NULL AND u.role IN ('driver','customer','fleet_owner')
		  AND (u.created_at `+tzDay+` BETWEEN $1::date - 13 AND $1::date - 7`, ds(today)).Scan(&cohort, &returned); err != nil {
		return nil, fmt.Errorf("analytics retention: %w", err)
	}
	if cohort > 0 {
		sm.Retention7 = round1(float64(returned) / float64(cohort) * 100)
	}

	// Воронка водителя: зарегистрировался → добавил машину → выходил на линию
	// (была точка геолокации) → принял заявку → завершил рейс. Когорта — за период.
	var d [5]int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*),
			COUNT(*) FILTER (WHERE EXISTS (SELECT 1 FROM vehicles v WHERE v.driver_id = dp.id)),
			COUNT(*) FILTER (WHERE EXISTS (SELECT 1 FROM geo_snapshots g WHERE g.driver_id = dp.id)),
			COUNT(*) FILTER (WHERE EXISTS (SELECT 1 FROM orders o WHERE o.assigned_driver_id = dp.id)),
			COUNT(*) FILTER (WHERE EXISTS (SELECT 1 FROM orders o WHERE o.assigned_driver_id = dp.id AND o.status = 'completed'))
		FROM users u LEFT JOIN driver_profiles dp ON dp.user_id = u.id
		WHERE u.role = 'driver' AND u.deleted_at IS NULL AND u.created_at >= $1`, from).
		Scan(&d[0], &d[1], &d[2], &d[3], &d[4]); err != nil {
		return nil, fmt.Errorf("analytics driver funnel: %w", err)
	}
	out.DriverFunnel = []entity.FunnelStep{
		{Key: "registered", Label: "Зарегистрировались", Count: d[0]},
		{Key: "vehicle", Label: "Добавили машину", Count: d[1]},
		{Key: "online", Label: "Выходили на линию", Count: d[2]},
		{Key: "accepted", Label: "Приняли заявку", Count: d[3]},
		{Key: "completed", Label: "Завершили рейс", Count: d[4]},
	}
	var c [4]int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*),
			COUNT(*) FILTER (WHERE EXISTS (SELECT 1 FROM orders o WHERE o.customer_id = u.id)),
			COUNT(*) FILTER (WHERE EXISTS (SELECT 1 FROM orders o WHERE o.customer_id = u.id AND o.assigned_driver_id IS NOT NULL)),
			COUNT(*) FILTER (WHERE EXISTS (SELECT 1 FROM orders o WHERE o.customer_id = u.id AND o.status = 'completed'))
		FROM users u WHERE u.role = 'customer' AND u.deleted_at IS NULL AND u.created_at >= $1`, from).
		Scan(&c[0], &c[1], &c[2], &c[3]); err != nil {
		return nil, fmt.Errorf("analytics customer funnel: %w", err)
	}
	out.CustomerFunnel = []entity.FunnelStep{
		{Key: "registered", Label: "Зарегистрировались", Count: c[0]},
		{Key: "ordered", Label: "Создали заявку", Count: c[1]},
		{Key: "matched", Label: "Нашли водителя", Count: c[2]},
		{Key: "completed", Label: "Получили груз", Count: c[3]},
	}

	// Сколько ждали отклика — заявки за период.
	var b [6]int
	if err := pool.QueryRow(ctx, `SELECT
			COUNT(*) FILTER (WHERE m IS NOT NULL AND m < 5),
			COUNT(*) FILTER (WHERE m >= 5 AND m < 15),
			COUNT(*) FILTER (WHERE m >= 15 AND m < 60),
			COUNT(*) FILTER (WHERE m >= 60 AND m < 360),
			COUNT(*) FILTER (WHERE m >= 360),
			COUNT(*) FILTER (WHERE m IS NULL)
		FROM (SELECT EXTRACT(EPOCH FROM (l.t - o.created_at)) / 60 AS m
			FROM orders o LEFT JOIN LATERAL (SELECT MIN(changed_at) t FROM order_status_log s
				WHERE s.order_id = o.id AND s.to_status = 'driver_picked') l ON true
			WHERE o.created_at >= $1) x`, from).Scan(&b[0], &b[1], &b[2], &b[3], &b[4], &b[5]); err != nil {
		return nil, fmt.Errorf("analytics accept buckets: %w", err)
	}
	out.AcceptTime = []entity.AcceptBucket{
		{Label: "до 5 мин", Count: b[0]}, {Label: "5–15 мин", Count: b[1]}, {Label: "15–60 мин", Count: b[2]},
		{Label: "1–6 ч", Count: b[3]}, {Label: "больше 6 ч", Count: b[4]}, {Label: "не приняли", Count: b[5]},
	}
	return out, nil
}

func ds(t time.Time) string { return t.Format("2006-01-02") }

func round1(v float64) float64 { return float64(int(v*10+0.5)) / 10 }
