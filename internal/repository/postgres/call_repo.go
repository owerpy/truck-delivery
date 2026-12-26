package postgres

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/truck-delivery/platform/internal/domain/entity"
)

// Двойное нажатие — это один звонок, а не два.
const callRepeatGap = 10 * time.Second

// SaveOrderCall записывает звонок по заявке. Кому звонят, решает сервер:
// заказчик — водителю, водитель — заказчику. Посторонних не записываем.
func (r *OverviewRepo) SaveOrderCall(ctx context.Context, callerID, orderID uuid.UUID, client string, now time.Time) error {
	_, err := r.db.Pool.Exec(ctx, `
		INSERT INTO call_taps (caller_id, target_user_id, target_phone, order_id, from_region, to_region, cargo, client, created_at)
		SELECT $1, tu.id, tu.phone, o.id, COALESCE(o.from_region, ''), COALESCE(o.to_region, ''),
		       COALESCE(o.cargo_description, ''), $3, $4
		FROM orders o
		JOIN driver_profiles dp ON dp.id = o.assigned_driver_id
		JOIN users tu ON tu.id = CASE WHEN o.customer_id = $1 THEN dp.user_id ELSE o.customer_id END
		WHERE o.id = $2 AND (o.customer_id = $1 OR dp.user_id = $1)
		  AND NOT EXISTS (SELECT 1 FROM call_taps c WHERE c.caller_id = $1 AND c.order_id = $2 AND c.created_at > $5)`,
		callerID, orderID, client, now, now.Add(-callRepeatGap))
	return err
}

// SaveAdCall записывает звонок по объявлению с доски.
func (r *OverviewRepo) SaveAdCall(ctx context.Context, callerID, adID uuid.UUID, client string, now time.Time) error {
	_, err := r.db.Pool.Exec(ctx, `
		INSERT INTO call_taps (caller_id, target_user_id, target_phone, ad_id, from_region, to_region, cargo,
		                       source_channel, source_link, client, created_at)
		SELECT $1, (SELECT u.id FROM users u
		             WHERE u.deleted_at IS NULL AND u.role::text <> 'admin'
		               AND u.phone = '+' || regexp_replace(a.contact_phone, '\D', '', 'g')
		             ORDER BY u.last_seen_at DESC NULLS LAST LIMIT 1),
		       a.contact_phone, a.id, COALESCE(a.from_region, ''), COALESCE(a.to_region, ''), COALESCE(a.cargo_desc, ''),
		       COALESCE(a.source_channel, ''), COALESCE(a.source_link, ''), $3, $4
		FROM board_ads a
		WHERE a.id = $2 AND COALESCE(a.contact_phone, '') <> ''
		  AND NOT EXISTS (SELECT 1 FROM call_taps c WHERE c.caller_id = $1 AND c.ad_id = $2 AND c.created_at > $5)`,
		callerID, adID, client, now, now.Add(-callRepeatGap))
	return err
}

const callSelect = `
	SELECT c.id, c.created_at,
	       cu.id::text, COALESCE(cu.full_name, ''), cu.phone, cu.role::text,
	       COALESCE(tu.id::text, ''), COALESCE(tu.full_name, ''), c.target_phone, COALESCE(tu.role::text, ''),
	       COALESCE(o.id::text, ''), COALESCE(o.order_number, ''), c.from_region, c.to_region, c.cargo,
	       c.source_channel, c.source_link, c.client
	FROM call_taps c
	JOIN users cu ON cu.id = c.caller_id
	LEFT JOIN users tu ON tu.id = c.target_user_id
	LEFT JOIN orders o ON o.id = c.order_id
	WHERE `

func (r *OverviewRepo) calls(ctx context.Context, where, tail string, args ...any) ([]entity.AdminCall, error) {
	rows, err := r.db.Pool.Query(ctx, callSelect+where+` ORDER BY c.created_at DESC, c.id DESC `+tail, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []entity.AdminCall{}
	for rows.Next() {
		var c entity.AdminCall
		if err := rows.Scan(&c.ID, &c.At, &c.Caller.ID, &c.Caller.FullName, &c.Caller.Phone, &c.Caller.Role,
			&c.Target.ID, &c.Target.FullName, &c.Target.Phone, &c.Target.Role,
			&c.OrderID, &c.OrderNumber, &c.FromRegion, &c.ToRegion, &c.Cargo, &c.Channel, &c.Link, &c.Client); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// CallList — звонки для панели, новые сверху. kind: orders, ads или пусто (все).
func (r *OverviewRepo) CallList(ctx context.Context, kind, q string, limit, offset int, now time.Time) ([]entity.AdminCall, int64, entity.AdminCallCounts, error) {
	var cnt entity.AdminCallCounts
	y, m, d := now.In(tashkentTZ).Date()
	today := time.Date(y, m, d, 0, 0, 0, 0, tashkentTZ)
	if err := r.db.Pool.QueryRow(ctx, `
		SELECT COUNT(*), COUNT(*) FILTER (WHERE created_at >= $1), COUNT(*) FILTER (WHERE created_at >= $2)
		FROM call_taps`, today, today.AddDate(0, 0, -6)).Scan(&cnt.All, &cnt.Today, &cnt.Week); err != nil {
		return nil, 0, cnt, err
	}
	where := `($1 = '' OR ($1 = 'orders' AND c.order_id IS NOT NULL) OR ($1 = 'ads' AND c.order_id IS NULL))
		AND ($2 = '' OR cu.full_name ILIKE $2 OR tu.full_name ILIKE $2 OR o.order_number ILIKE $2
		     OR c.from_region ILIKE $2 OR c.to_region ILIKE $2
		     OR ($3 <> '' AND (regexp_replace(cu.phone, '\D', '', 'g') LIKE $3 OR regexp_replace(c.target_phone, '\D', '', 'g') LIKE $3)))`
	like, phone := likePattern(q), phonePattern(q)
	var total int64
	if err := r.db.Pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM call_taps c JOIN users cu ON cu.id = c.caller_id
		LEFT JOIN users tu ON tu.id = c.target_user_id LEFT JOIN orders o ON o.id = c.order_id
		WHERE `+where, kind, like, phone).Scan(&total); err != nil {
		return nil, 0, cnt, err
	}
	list, err := r.calls(ctx, where, `LIMIT $4 OFFSET $5`, kind, like, phone, limit, offset)
	return list, total, cnt, err
}
