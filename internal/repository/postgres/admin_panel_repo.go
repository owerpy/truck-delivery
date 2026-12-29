package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/truck-delivery/platform/internal/domain/entity"
	"github.com/truck-delivery/platform/pkg/adminauth"
)

// tashkentTZ — «сегодня» в панели считается по Ташкенту. Фиксированная зона,
// чтобы не зависеть от того, есть ли в образе база часовых поясов.
var tashkentTZ = time.FixedZone("UZT", 5*3600)

// regionStems — как в панели (normRegion): регионы люди пишут по-разному,
// поэтому фильтр ищет по основе слова, а не по точному написанию.
var regionStems = map[string]string{
	"Каракалпакстан":           "каракалп|қорақалп|qoraqalp|qoraqolp|qaraqalp|karakalp|нукус|nukus",
	"Андижанская область":      "андиж|andij|andiz",
	"Бухарская область":        "бухар|бухор|buxor|buxar|bukhar|buhar",
	"Джизакская область":       "джизак|жиззах|jizzax|jizzakh|djizak|jizak",
	"Кашкадарьинская область":  "кашкадар|қашқадар|qashqadar|kashkadar|карши|qarshi",
	"Навоийская область":       "навои|навоий|navoi",
	"Наманганская область":     "наманган|namangan",
	"Самаркандская область":    "самарканд|самарқанд|samarqand|samarkand",
	"Сурхандарьинская область": "сурхандар|сурхондар|surxondar|surkhandar|термез|termiz",
	"Сырдарьинская область":    "сырдар|сирдар|sirdar|syrdar|гулистан|guliston",
	"Ферганская область":       "ферган|фарғон|фаргон|farg|fergan",
	"Хорезмская область":       "хорезм|хоразм|хоразим|xorazm|khorezm|horezm|ургенч|urganch",
}

// peopleBase — человек вместе с машиной, документами, числом заявок и оценкой.
const peopleBase = `
	WITH base AS (
		SELECT u.id, COALESCE(u.full_name, '') AS full_name, u.phone, COALESCE(u.company_name, '') AS company_name,
		       u.role::text AS role, u.user_type::text AS user_type, COALESCE(u.region, '') AS region,
		       u.status::text AS status, u.created_at, u.last_seen_at, COALESCE(u.last_seen_source, '') AS last_seen_source, COALESCE(u.app_version, '') AS app_version,
		       (u.telegram_id IS NOT NULL OR tg.telegram_id IS NOT NULL) AS tg_linked, COALESCE(tg.username, '') AS tg_username,
		       COALESCE(v.model, '') AS vehicle_model, COALESCE(v.plate_number, '') AS plate_number,
		       COALESCE(v.type::text, '') AS vehicle_type, COALESCE(v.capacity_kg, 0)::float8 AS capacity_kg,
		       COALESCE(d.docs, 'none') AS docs, COALESCE(t.trips, 0) AS trips, r.rating, COALESCE(r.ratings, 0) AS ratings,
		       translate(lower(COALESCE(u.region, '')), 'ʻʼ’‘` + "`" + `''', '') AS region_key
		FROM users u
		LEFT JOIN LATERAL (SELECT telegram_id, username FROM telegram_contacts c
		                   WHERE c.telegram_id = u.telegram_id OR c.phone = u.phone
		                   ORDER BY (c.phone = u.phone) DESC, c.updated_at DESC LIMIT 1) tg ON true
		LEFT JOIN LATERAL (SELECT id FROM driver_profiles WHERE user_id = u.id LIMIT 1) dp ON true
		LEFT JOIN LATERAL (SELECT model, plate_number, type, capacity_kg FROM vehicles
		                   WHERE driver_id = dp.id ORDER BY created_at DESC LIMIT 1) v ON true
		LEFT JOIN LATERAL (SELECT CASE WHEN bool_or(status = 'pending') THEN 'pending'
		                               WHEN bool_or(status = 'rejected') THEN 'rejected'
		                               WHEN bool_or(status = 'verified') THEN 'verified' END AS docs
		                   FROM driver_documents WHERE driver_id = dp.id) d ON true
		LEFT JOIN LATERAL (SELECT COUNT(*) AS trips FROM orders o
		                   WHERE o.customer_id = u.id OR o.assigned_driver_id = dp.id) t ON true
		LEFT JOIN LATERAL (SELECT AVG(score)::float8 AS rating, COUNT(*) AS ratings
		                   FROM ratings WHERE driver_id = dp.id) r ON true
		WHERE u.deleted_at IS NULL
	)`

const personCols = `id::text, full_name, phone, company_name, role, user_type, region, status, created_at,
	last_seen_at, last_seen_source, app_version, tg_linked, tg_username, vehicle_model, plate_number, vehicle_type, capacity_kg, docs, trips, rating, ratings`

func personDest(p *entity.AdminPerson) []any {
	return []any{&p.ID, &p.FullName, &p.Phone, &p.CompanyName, &p.Role, &p.UserType, &p.Region, &p.Status, &p.CreatedAt,
		&p.LastSeenAt, &p.LastSeenSource, &p.AppVersion, &p.TGLinked, &p.TGUsername, &p.VehicleModel, &p.PlateNumber, &p.VehicleType, &p.CapacityKg,
		&p.Docs, &p.Trips, &p.Rating, &p.Ratings}
}

func oneOf(v string, allowed ...string) bool {
	for _, a := range allowed {
		if v == a {
			return true
		}
	}
	return false
}

// peopleWhere собирает условия фильтров. Значения, которых панель не предлагает,
// молча пропускаются: в запрос попадают только параметры, не куски текста.
func peopleWhere(f entity.AdminPeopleFilter, withRole bool, now time.Time) (string, []any) {
	conds := []string{"TRUE"}
	var args []any
	add := func(cond string, vals ...any) {
		for _, v := range vals {
			args = append(args, v)
			cond = strings.Replace(cond, "?", "$"+strconv.Itoa(len(args)), 1)
		}
		conds = append(conds, cond)
	}
	if withRole && oneOf(f.Role, "customer", "driver", "fleet_owner", "admin", "dispatcher") {
		add("role = ?", f.Role)
	}
	if oneOf(f.Status, "active", "blocked", "pending") {
		add("status = ?", f.Status)
	}
	if oneOf(f.Docs, "verified", "pending", "rejected", "none") {
		add("docs = ?", f.Docs)
	}
	if r := strings.TrimSpace(f.Region); r != "" {
		const tash, obl = "ташк|тошк|toshk|tashk|tshkent", "обл|вил|vil|obl"
		switch {
		case r == "Ташкент":
			add("(region_key ~ ? AND region_key !~ ?)", tash, obl)
		case r == "Ташкентская область":
			add("(region_key ~ ? AND region_key ~ ?)", tash, obl)
		default:
			if stem, ok := regionStems[r]; ok {
				add("(region_key !~ ? AND region_key ~ ?)", tash, stem)
			} else {
				add("region = ?", r)
			}
		}
	}
	day := 24 * time.Hour
	switch f.Seen {
	case "today":
		y, m, d := now.In(tashkentTZ).Date()
		add("last_seen_at >= ?", time.Date(y, m, d, 0, 0, 0, 0, tashkentTZ))
	case "7":
		add("last_seen_at >= ?", now.Add(-7*day))
	case "30":
		add("last_seen_at >= ?", now.Add(-30*day))
	case "older":
		add("(last_seen_at IS NULL OR last_seen_at < ?)", now.Add(-30*day))
	}
	if f.Reg == "today" {
		y, m, d := now.In(tashkentTZ).Date()
		add("created_at >= ?", time.Date(y, m, d, 0, 0, 0, 0, tashkentTZ))
	}
	if oneOf(f.Reg, "7", "30", "90") {
		n, _ := strconv.Atoi(f.Reg)
		add("created_at >= ?", now.Add(-time.Duration(n)*day))
	}
	if entity.VehicleType(f.Body).Valid() {
		add("vehicle_type = ?", f.Body)
	}
	switch f.Tons {
	case "lt5":
		conds = append(conds, "capacity_kg > 0 AND capacity_kg < 5000")
	case "5-10":
		conds = append(conds, "capacity_kg >= 5000 AND capacity_kg < 10000")
	case "10-20":
		conds = append(conds, "capacity_kg >= 10000 AND capacity_kg < 20000")
	case "gt20":
		conds = append(conds, "capacity_kg >= 20000")
	}
	switch f.Trips {
	case "0":
		conds = append(conds, "trips = 0")
	case "1-5":
		conds = append(conds, "trips BETWEEN 1 AND 5")
	case "gt5":
		conds = append(conds, "trips > 5")
	}
	switch f.Rating {
	case "45":
		conds = append(conds, "rating >= 4.5")
	case "4":
		conds = append(conds, "rating >= 4 AND rating < 4.5")
	case "lt4":
		conds = append(conds, "rating < 4")
	case "none":
		conds = append(conds, "ratings = 0")
	}
	if oneOf(f.Kind, "legal", "individual") {
		add("user_type = ?", f.Kind)
	}
	// Ник ищут и с собачкой, и без неё.
	if like := likePattern(strings.TrimPrefix(strings.TrimSpace(f.Q), "@")); like != "" {
		if ph := phonePattern(f.Q); ph != "" {
			add(`(full_name ILIKE ? OR company_name ILIKE ? OR tg_username ILIKE ? OR regexp_replace(phone, '\D', '', 'g') LIKE ?)`, like, like, like, ph)
		} else {
			add("(full_name ILIKE ? OR company_name ILIKE ? OR tg_username ILIKE ? OR phone ILIKE ?)", like, like, like, like)
		}
	}
	return strings.Join(conds, " AND "), args
}

var peopleSort = map[string]string{
	"seen":   "last_seen_at DESC NULLS LAST, created_at DESC",
	"new":    "created_at DESC",
	"trips":  "trips DESC, created_at DESC",
	"rating": "rating DESC NULLS LAST, ratings DESC",
	"name":   "NULLIF(full_name, '') ASC NULLS LAST",
}

// People — страница списка людей по фильтрам и число людей каждой роли
// при тех же фильтрах (для кнопок выбора роли).
func (r *OverviewRepo) People(ctx context.Context, f entity.AdminPeopleFilter, limit, offset int, now time.Time) ([]entity.AdminPerson, int64, map[string]int64, error) {
	where, args := peopleWhere(f, true, now)
	order := peopleSort[f.Sort]
	if order == "" {
		order = peopleSort["seen"]
	}
	q := peopleBase + ` SELECT ` + personCols + `, COUNT(*) OVER() FROM base WHERE ` + where +
		` ORDER BY ` + order + `, id LIMIT $` + strconv.Itoa(len(args)+1) + ` OFFSET $` + strconv.Itoa(len(args)+2)
	rows, err := r.db.Pool.Query(ctx, q, append(args, limit, offset)...)
	if err != nil {
		return nil, 0, nil, err
	}
	defer rows.Close()
	out := []entity.AdminPerson{}
	var total int64
	for rows.Next() {
		var p entity.AdminPerson
		if err := rows.Scan(append(personDest(&p), &total)...); err != nil {
			return nil, 0, nil, err
		}
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, nil, err
	}
	// Страница дальше последней пуста, но общее число всё равно нужно.
	if len(out) == 0 && offset > 0 {
		if err := r.db.Pool.QueryRow(ctx, peopleBase+` SELECT COUNT(*) FROM base WHERE `+where, args...).Scan(&total); err != nil {
			return nil, 0, nil, err
		}
	}
	w2, a2 := peopleWhere(f, false, now)
	crow, err := r.db.Pool.Query(ctx, peopleBase+` SELECT role, COUNT(*) FROM base WHERE `+w2+` GROUP BY role`, a2...)
	if err != nil {
		return nil, 0, nil, err
	}
	defer crow.Close()
	counts := map[string]int64{}
	for crow.Next() {
		var role string
		var n int64
		if err := crow.Scan(&role, &n); err != nil {
			return nil, 0, nil, err
		}
		counts[role] = n
	}
	return out, total, counts, crow.Err()
}

// Person — карточка человека. nil, если такого нет.
func (r *OverviewRepo) Person(ctx context.Context, id uuid.UUID) (*entity.AdminPersonDetail, error) {
	d := &entity.AdminPersonDetail{Orders: []entity.AdminPersonOrder{}}
	err := r.db.Pool.QueryRow(ctx, peopleBase+` SELECT `+personCols+` FROM base WHERE id = $1`, id).Scan(personDest(&d.AdminPerson)...)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	rows, err := r.db.Pool.Query(ctx, `
		SELECT o.id::text, COALESCE(o.order_number, ''), o.from_region, o.to_region, o.status::text, o.confirm_state, o.created_at
		FROM orders o
		WHERE o.customer_id = $1 OR o.assigned_driver_id IN (SELECT id FROM driver_profiles WHERE user_id = $1)
		ORDER BY o.created_at DESC LIMIT 6`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var o entity.AdminPersonOrder
		if err := rows.Scan(&o.ID, &o.OrderNumber, &o.FromRegion, &o.ToRegion, &o.Status, &o.ConfirmState, &o.CreatedAt); err != nil {
			return nil, err
		}
		d.Orders = append(d.Orders, o)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	d.Calls, err = r.calls(ctx, `(c.caller_id = $1 OR c.target_user_id = $1)`, `LIMIT 10`, id)
	return d, err
}

// OrderDetail — карточка заявки с ходом по статусам. nil, если такой нет.
func (r *OverviewRepo) OrderDetail(ctx context.Context, id uuid.UUID) (*entity.AdminOrderDetail, error) {
	d := &entity.AdminOrderDetail{History: []entity.AdminOrderStep{}}
	o := &d.AdminOrder
	var cu, du entity.AdminOrderParty
	err := r.db.Pool.QueryRow(ctx, `
		SELECT o.id::text, COALESCE(o.order_number, ''), o.status::text, o.confirm_state,
		       o.from_region, o.to_region, o.from_country, o.to_country,
		       COALESCE(o.cargo_description, ''), COALESCE(o.weight_kg, 0)::float8, o.vehicle_type_req::text,
		       o.total_cost::float8, o.offered_price::float8, o.created_at, o.scheduled_at,
		       o.customer_id::text, o.assigned_driver_id::text,
		       COALESCE(cu.full_name, ''), COALESCE(cu.phone, ''),
		       COALESCE(du.id::text, ''), COALESCE(du.full_name, ''), COALESCE(du.phone, ''),
		       COALESCE(o.load_address, ''), COALESCE(o.unload_address, ''), COALESCE(o.volume_m3, 0)::float8,
		       o.delivery_type::text, o.updated_at
		FROM orders o
		LEFT JOIN users cu ON cu.id = o.customer_id
		LEFT JOIN driver_profiles dp ON dp.id = o.assigned_driver_id
		LEFT JOIN users du ON du.id = dp.user_id
		WHERE o.id = $1`, id).Scan(&o.ID, &o.OrderNumber, &o.Status, &o.ConfirmState,
		&o.FromRegion, &o.ToRegion, &o.FromCountry, &o.ToCountry,
		&o.CargoDescription, &o.WeightKg, &o.VehicleType,
		&o.TotalCost, &o.OfferedPrice, &o.CreatedAt, &o.ScheduledAt,
		&o.CustomerID, &o.AssignedDriverID,
		&cu.FullName, &cu.Phone, &du.ID, &du.FullName, &du.Phone,
		&d.LoadAddress, &d.UnloadAddress, &d.VolumeM3, &d.DeliveryType, &d.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	cu.ID = o.CustomerID
	if cu.FullName != "" || cu.Phone != "" {
		o.Customer = &cu
	}
	if du.ID != "" {
		o.Driver = &du
	}
	rows, err := r.db.Pool.Query(ctx, `
		SELECT COALESCE(from_status::text, ''), to_status::text, changed_at
		FROM order_status_log WHERE order_id = $1 ORDER BY changed_at, id`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var s entity.AdminOrderStep
		if err := rows.Scan(&s.From, &s.To, &s.At); err != nil {
			return nil, err
		}
		d.History = append(d.History, s)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	d.Calls, err = r.calls(ctx, `c.order_id = $1`, `LIMIT 20`, id)
	return d, err
}

// ============ журнал действий ============

// AuditAdd записывает действие сотрудника. actorID == uuid.Nil — действие системы.
func (r *OverviewRepo) AuditAdd(ctx context.Context, actorID uuid.UUID, action, targetID string, details map[string]any) error {
	if details == nil {
		details = map[string]any{}
	}
	raw, err := json.Marshal(details)
	if err != nil {
		return err
	}
	var actor any
	if actorID != uuid.Nil {
		actor = actorID
	}
	_, err = r.db.Pool.Exec(ctx, `
		INSERT INTO admin_audit_log (actor_id, action, target_id, details) VALUES ($1, $2, $3, $4::jsonb)`,
		actor, action, targetID, string(raw))
	return err
}

var auditGroups = map[string]string{
	"orders":   "/orders/|^AUTO ",
	"users":    "/users/",
	"docs":     "/documents/",
	"support":  "/support/",
	"deletion": "/deletion-requests/",
	"settings": "/goals|/rules/|/app/releases|/team|/board/",
}

// AuditList — журнал, свежие записи сверху. Имя того, над кем совершено
// действие, подставляется по номеру записи: человек, заявка, документ, обращение.
func (r *OverviewRepo) AuditList(ctx context.Context, group string, limit, offset int) ([]entity.AuditEntry, int64, error) {
	rows, err := r.db.Pool.Query(ctx, `
		SELECT l.id, l.at, COALESCE(l.actor_id::text, ''), COALESCE(a.full_name, ''), COALESCE(a.phone, ''),
		       l.action, l.target_id,
		       COALESCE(NULLIF(tu.full_name, ''), tu.phone, o.order_number, NULLIF(du.full_name, ''), du.phone,
		                NULLIF(su.full_name, ''), su.phone, adr.phone, ''),
		       l.details::text, l.total
		FROM (SELECT *, COUNT(*) OVER() AS total FROM admin_audit_log
		      WHERE ($1 = '' OR action ~ $1) ORDER BY at DESC, id DESC LIMIT $2 OFFSET $3) l
		LEFT JOIN users a ON a.id = l.actor_id
		LEFT JOIN users tu ON tu.id::text = l.target_id
		LEFT JOIN orders o ON o.id::text = l.target_id
		LEFT JOIN driver_documents dd ON dd.id::text = l.target_id
		LEFT JOIN driver_profiles ddp ON ddp.id = dd.driver_id
		LEFT JOIN users du ON du.id = ddp.user_id
		LEFT JOIN support_tickets st ON st.id::text = l.target_id
		LEFT JOIN users su ON su.id = st.user_id
		LEFT JOIN account_deletion_requests adr ON adr.id::text = l.target_id
		ORDER BY l.at DESC, l.id DESC`, auditGroups[group], limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []entity.AuditEntry{}
	var total int64
	for rows.Next() {
		var e entity.AuditEntry
		var raw string
		if err := rows.Scan(&e.ID, &e.At, &e.ActorID, &e.ActorName, &e.ActorPhone, &e.Action, &e.TargetID, &e.TargetLabel, &raw, &total); err != nil {
			return nil, 0, err
		}
		e.Details = map[string]any{}
		_ = json.Unmarshal([]byte(raw), &e.Details)
		out = append(out, e)
	}
	return out, total, rows.Err()
}

// ============ состояние системы и правило для зависших заявок ============

// SystemFacts — что база знает о работе сервиса прямо сейчас.
func (r *OverviewRepo) SystemFacts(ctx context.Context, now time.Time) (*entity.SystemFacts, error) {
	f := &entity.SystemFacts{}
	t0 := time.Now()
	if err := r.db.Pool.QueryRow(ctx, `SELECT pg_size_pretty(pg_database_size(current_database()))`).Scan(&f.DBSize); err != nil {
		return nil, err
	}
	f.DBLatencyMs = time.Since(t0).Milliseconds()
	// Таблицу версий ведёт инструмент миграций; в базе, собранной иначе, её может не быть.
	_ = r.db.Pool.QueryRow(ctx, `SELECT version FROM schema_migrations LIMIT 1`).Scan(&f.Migration)
	y, m, d := now.In(tashkentTZ).Date()
	today := time.Date(y, m, d, 0, 0, 0, 0, tashkentTZ)
	err := r.db.Pool.QueryRow(ctx, `
		SELECT (SELECT COUNT(*) FROM otps WHERE channel = 'sms' AND created_at >= $1),
		       (SELECT COUNT(*) FROM otps WHERE channel = 'telegram' AND created_at >= $1),
		       (SELECT MAX(created_at) FROM otps),
		       (SELECT COUNT(*) FROM telegram_contacts),
		       (SELECT COUNT(*) FROM board_channels WHERE is_active),
		       (SELECT COUNT(*) FROM board_ads WHERE created_at >= $2),
		       (SELECT MAX(created_at) FROM board_ads),
		       (SELECT COUNT(*) FROM users WHERE deleted_at IS NULL AND COALESCE(fcm_token, '') <> ''),
		       (SELECT COUNT(DISTINCT driver_id) FROM geo_snapshots WHERE created_at >= $3),
		       (SELECT MAX(created_at) FROM geo_snapshots),
		       COALESCE((SELECT version FROM app_releases WHERE lower(platform) = 'android' AND is_published
		                 ORDER BY created_at DESC LIMIT 1), ''),
		       COALESCE((SELECT version FROM app_releases WHERE lower(platform) = 'ios' AND is_published
		                 ORDER BY created_at DESC LIMIT 1), '')`,
		today, now.Add(-24*time.Hour), now.Add(-10*time.Minute)).Scan(
		&f.SMSToday, &f.TelegramToday, &f.LastCodeAt, &f.TelegramLinked, &f.BoardChannels, &f.BoardAds24h,
		&f.BoardLastAdAt, &f.PushDevices, &f.DriversOnline, &f.LastGeoAt, &f.AndroidVersion, &f.IOSVersion)
	if err != nil {
		return nil, err
	}
	if f.StaleDays, err = r.StaleRule(ctx); err != nil {
		return nil, err
	}
	return f, nil
}

// StaleCounts — сколько заявок сейчас ищут водителя дольше каждого из сроков.
func (r *OverviewRepo) StaleCounts(ctx context.Context, now time.Time, days []int) (map[string]int64, error) {
	out := map[string]int64{}
	for _, d := range days {
		var n int64
		if err := r.db.Pool.QueryRow(ctx, `
			SELECT COUNT(*) FROM orders WHERE status IN ('created', 'searching') AND `+quietSince+` < $1`,
			now.Add(-time.Duration(d)*24*time.Hour)).Scan(&n); err != nil {
			return nil, err
		}
		out[strconv.Itoa(d)] = n
	}
	return out, nil
}

// StaleRule — через сколько дней без водителя заявка закрывается сама. 0 — не закрывать.
func (r *OverviewRepo) StaleRule(ctx context.Context) (int, error) {
	var raw []byte
	err := r.db.Pool.QueryRow(ctx, `SELECT value FROM admin_settings WHERE key = 'stale_rule'`).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	var v struct {
		Days int `json:"days"`
	}
	_ = json.Unmarshal(raw, &v)
	return v.Days, nil
}

func (r *OverviewRepo) SetStaleRule(ctx context.Context, days int) error {
	_, err := r.db.Pool.Exec(ctx, `
		INSERT INTO admin_settings (key, value, updated_at) VALUES ('stale_rule', jsonb_build_object('days', $1::int), NOW())
		ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, updated_at = NOW()`, days)
	return err
}

// TrucksRule – показывать ли заказчикам свободные машины. Пока не включили – нет.
func (r *OverviewRepo) TrucksRule(ctx context.Context) (bool, error) {
	var on bool
	err := r.db.Pool.QueryRow(ctx, `SELECT COALESCE((value->>'on')::bool, FALSE) FROM admin_settings WHERE key = 'trucks_rule'`).Scan(&on)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return on, err
}

func (r *OverviewRepo) SetTrucksRule(ctx context.Context, on bool) error {
	_, err := r.db.Pool.Exec(ctx, `
		INSERT INTO admin_settings (key, value, updated_at) VALUES ('trucks_rule', jsonb_build_object('on', $1::bool), NOW())
		ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, updated_at = NOW()`, on)
	return err
}

// AdMessage — сообщение автору объявления; nil, если в админке его ещё не меняли.
func (r *OverviewRepo) AdMessage(ctx context.Context) (*entity.AdMessage, error) {
	var raw []byte
	err := r.db.Pool.QueryRow(ctx, `SELECT value FROM admin_settings WHERE key = 'ad_message'`).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var m entity.AdMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, err
	}
	return &m, nil
}

// SetAdMessage сохраняет сообщение; nil возвращает исходное.
func (r *OverviewRepo) SetAdMessage(ctx context.Context, m *entity.AdMessage) error {
	if m == nil {
		_, err := r.db.Pool.Exec(ctx, `DELETE FROM admin_settings WHERE key = 'ad_message'`)
		return err
	}
	raw, err := json.Marshal(m)
	if err != nil {
		return err
	}
	_, err = r.db.Pool.Exec(ctx, `
		INSERT INTO admin_settings (key, value, updated_at) VALUES ('ad_message', $1::jsonb, NOW())
		ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, updated_at = NOW()`, string(raw))
	return err
}

// ============ команда и доступ ============

// StaffRole — роль сотрудника в панели. Пока таблица пуста (enabled == false),
// действует прежний порядок и каждый администратор — владелец.
// При включённых доступах пустая роль значит «в команде не числится».
func (r *OverviewRepo) StaffRole(ctx context.Context, userID uuid.UUID) (role string, enabled bool, err error) {
	var n int64
	err = r.db.Pool.QueryRow(ctx, `
		SELECT (SELECT COUNT(*) FROM admin_staff),
		       COALESCE((SELECT staff_role FROM admin_staff WHERE user_id = $1), '')`, userID).Scan(&n, &role)
	if err != nil {
		return "", false, err
	}
	if n == 0 {
		return "owner", false, nil
	}
	return role, true, nil
}

// StaffList — все, у кого есть вход администратора, с ролью в команде.
func (r *OverviewRepo) StaffList(ctx context.Context) ([]entity.StaffMember, error) {
	rows, err := r.db.Pool.Query(ctx, `
		SELECT u.id::text, COALESCE(u.full_name, ''), u.phone, u.status::text, COALESCE(s.staff_role, ''),
		       u.created_at, u.last_seen_at, COALESCE(s.password_hash, '') <> ''
		FROM users u LEFT JOIN admin_staff s ON s.user_id = u.id
		WHERE u.role = 'admin' AND u.deleted_at IS NULL AND (s.user_id IS NOT NULL OR u.status <> 'pending')
		ORDER BY (s.staff_role = 'owner') DESC NULLS LAST, u.created_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []entity.StaffMember{}
	for rows.Next() {
		var m entity.StaffMember
		if err := rows.Scan(&m.ID, &m.FullName, &m.Phone, &m.Status, &m.StaffRole, &m.CreatedAt, &m.LastSeenAt, &m.HasPassword); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// StaffEnable включает личные доступы: тот, кто нажал, становится владельцем.
// С этого момента в панель попадают только те, кто числится в команде.
func (r *OverviewRepo) StaffEnable(ctx context.Context, ownerID uuid.UUID) error {
	tag, err := r.db.Pool.Exec(ctx, `
		INSERT INTO admin_staff (user_id, staff_role, added_by)
		SELECT $1, 'owner', $1 WHERE NOT EXISTS (SELECT 1 FROM admin_staff)`, ownerID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return entity.ErrStaffEnabled
	}
	return nil
}

var nonDigits = regexp.MustCompile(`\D`)

// StaffAdd добавляет сотрудника по номеру телефона. Если входа администратора
// с таким номером ещё нет, он создаётся; войти сотрудник сможет
// со своим паролем и кодом на этот номер. passHash — bcrypt-хеш личного пароля.
func (r *OverviewRepo) StaffAdd(ctx context.Context, phone, fullName, staffRole, passHash string, addedBy uuid.UUID) (*entity.StaffMember, error) {
	digits := nonDigits.ReplaceAllString(phone, "")
	if len(digits) != 12 || !strings.HasPrefix(digits, "998") {
		return nil, entity.ErrBadPhone
	}
	phone = "+" + digits
	fullName = strings.TrimSpace(fullName)
	tx, err := r.db.Pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var id uuid.UUID
	err = tx.QueryRow(ctx, `SELECT id FROM users WHERE phone = $1 AND role = 'admin' AND deleted_at IS NULL`, phone).Scan(&id)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		id = uuid.New()
		if _, err = tx.Exec(ctx, `
			INSERT INTO users (id, phone, full_name, role, user_type, status, is_verified, invite_code, created_at, updated_at)
			VALUES ($1, $2, $3, 'admin', 'individual', 'active', TRUE, $4, NOW(), NOW())`,
			id, phone, fullName, entity.GenerateInviteCode()); err != nil {
			return nil, err
		}
	case err != nil:
		return nil, err
	default:
		if _, err = tx.Exec(ctx, `
			UPDATE users SET status = 'active', full_name = COALESCE(NULLIF($2, ''), full_name), updated_at = NOW()
			WHERE id = $1`, id, fullName); err != nil {
			return nil, err
		}
	}
	if _, err = tx.Exec(ctx, `
		INSERT INTO admin_staff (user_id, staff_role, added_by, password_hash) VALUES ($1, $2, $3, $4)
		ON CONFLICT (user_id) DO UPDATE SET staff_role = EXCLUDED.staff_role, password_hash = EXCLUDED.password_hash`,
		id, staffRole, addedBy, passHash); err != nil {
		return nil, err
	}
	if err = tx.Commit(ctx); err != nil {
		return nil, err
	}
	return &entity.StaffMember{ID: id.String(), FullName: fullName, Phone: phone, Status: "active",
		StaffRole: staffRole, HasPassword: passHash != ""}, nil
}

// StaffSetPassword задаёт сотруднику новый личный пароль, прежний перестаёт подходить.
func (r *OverviewRepo) StaffSetPassword(ctx context.Context, userID uuid.UUID, passHash string) error {
	tag, err := r.db.Pool.Exec(ctx, `UPDATE admin_staff SET password_hash = $2 WHERE user_id = $1`, userID, passHash)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return nil
}

// StaffLogin — по номеру телефона: личный пароль, роль и включены ли доступы.
func (r *OverviewRepo) StaffLogin(ctx context.Context, phone string) (adminauth.StaffLogin, error) {
	var s adminauth.StaffLogin
	err := r.db.Pool.QueryRow(ctx, `
		SELECT EXISTS(SELECT 1 FROM admin_staff), COALESCE(MAX(s.staff_role), ''), COALESCE(MAX(s.password_hash), '')
		FROM users u JOIN admin_staff s ON s.user_id = u.id
		WHERE u.phone = $1 AND u.role = 'admin' AND u.deleted_at IS NULL`, phone).Scan(&s.Enabled, &s.Role, &s.Hash)
	return s, err
}

// StaffByTelegram — от чьего имени этот аккаунт Telegram входит в панель; nil — не входит.
func (r *OverviewRepo) StaffByTelegram(ctx context.Context, telegramID int64) (*adminauth.TelegramStaff, error) {
	var s adminauth.TelegramStaff
	err := r.db.Pool.QueryRow(ctx, `
		SELECT u.id, u.phone, t.pass_mark, s.staff_role, COALESCE(s.password_hash, '')
		FROM staff_telegram t
		JOIN users u ON u.id = t.user_id AND u.role = 'admin' AND u.deleted_at IS NULL AND u.status <> 'blocked'
		JOIN admin_staff s ON s.user_id = u.id
		WHERE t.telegram_id = $1`, telegramID).Scan(&s.UserID, &s.Phone, &s.PassMark, &s.Login.Role, &s.Login.Hash)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	s.Login.Enabled = true
	return &s, nil
}

// StaffTelegramLogin запоминает удачный вход и отпечаток пароля, с которым он сделан.
func (r *OverviewRepo) StaffTelegramLogin(ctx context.Context, telegramID int64, passMark string) error {
	_, err := r.db.Pool.Exec(ctx, `UPDATE staff_telegram SET pass_mark = $2, last_login_at = NOW() WHERE telegram_id = $1`, telegramID, passMark)
	return err
}

// lastOwner — правда, если этот сотрудник единственный владелец.
func (r *OverviewRepo) lastOwner(ctx context.Context, userID uuid.UUID) (bool, error) {
	var isOwner bool
	var owners int64
	err := r.db.Pool.QueryRow(ctx, `
		SELECT EXISTS(SELECT 1 FROM admin_staff WHERE user_id = $1 AND staff_role = 'owner'),
		       (SELECT COUNT(*) FROM admin_staff WHERE staff_role = 'owner')`, userID).Scan(&isOwner, &owners)
	return isOwner && owners <= 1, err
}

// StaffSetRole меняет роль сотрудника. Последнего владельца понизить нельзя.
func (r *OverviewRepo) StaffSetRole(ctx context.Context, userID uuid.UUID, staffRole string) error {
	if staffRole != "owner" {
		last, err := r.lastOwner(ctx, userID)
		if err != nil {
			return err
		}
		if last {
			return entity.ErrLastOwner
		}
	}
	tag, err := r.db.Pool.Exec(ctx, `UPDATE admin_staff SET staff_role = $2 WHERE user_id = $1`, userID, staffRole)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return nil
}

// StaffRemove убирает сотрудника из команды и закрывает ему вход.
func (r *OverviewRepo) StaffRemove(ctx context.Context, userID uuid.UUID) error {
	last, err := r.lastOwner(ctx, userID)
	if err != nil {
		return err
	}
	if last {
		return entity.ErrLastOwner
	}
	tx, err := r.db.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	tag, err := tx.Exec(ctx, `DELETE FROM admin_staff WHERE user_id = $1`, userID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	if _, err = tx.Exec(ctx, `UPDATE users SET status = 'blocked', updated_at = NOW() WHERE id = $1 AND role = 'admin'`, userID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
