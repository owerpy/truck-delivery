package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/truck-delivery/platform/internal/domain/entity"
	domainerrors "github.com/truck-delivery/platform/internal/domain/errors"
)

// EngageRepo — маршруты-подписки, постоянные водители, цели, сводки.
type EngageRepo struct{ db *DB }

func NewEngageRepo(db *DB) *EngageRepo { return &EngageRepo{db: db} }

const routeCols = `id, user_id, from_country, from_region, to_country, to_region, vehicle_type, is_active, created_at`

func (r *EngageRepo) ListRoutes(ctx context.Context, userID uuid.UUID) ([]*entity.RouteSubscription, error) {
	rows, err := r.db.Pool.Query(ctx,
		`SELECT `+routeCols+` FROM route_subscriptions WHERE user_id=$1 ORDER BY created_at`, userID)
	if err != nil {
		return nil, fmt.Errorf("EngageRepo.ListRoutes: %w", err)
	}
	defer rows.Close()
	var out []*entity.RouteSubscription
	for rows.Next() {
		var s entity.RouteSubscription
		if err := rows.Scan(&s.ID, &s.UserID, &s.FromCountry, &s.FromRegion, &s.ToCountry, &s.ToRegion,
			&s.VehicleType, &s.IsActive, &s.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, &s)
	}
	return out, rows.Err()
}

func (r *EngageRepo) CreateRoute(ctx context.Context, s *entity.RouteSubscription) error {
	_, err := r.db.Pool.Exec(ctx, `INSERT INTO route_subscriptions
		(id, user_id, from_country, from_region, to_country, to_region, vehicle_type, is_active, created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
		s.ID, s.UserID, s.FromCountry, s.FromRegion, s.ToCountry, s.ToRegion, s.VehicleType, s.IsActive, s.CreatedAt)
	if err != nil {
		return fmt.Errorf("EngageRepo.CreateRoute: %w", err)
	}
	// Строка настроек нужна для утренней сводки — создаём её вместе с первым маршрутом.
	_, err = r.db.Pool.Exec(ctx,
		`INSERT INTO user_engagement (user_id) VALUES ($1) ON CONFLICT (user_id) DO NOTHING`, s.UserID)
	return err
}

func (r *EngageRepo) SetRouteActive(ctx context.Context, userID, id uuid.UUID, active bool) error {
	tag, err := r.db.Pool.Exec(ctx,
		`UPDATE route_subscriptions SET is_active=$3 WHERE id=$1 AND user_id=$2`, id, userID, active)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return domainerrors.ErrNotFound
	}
	return nil
}

func (r *EngageRepo) DeleteRoute(ctx context.Context, userID, id uuid.UUID) error {
	tag, err := r.db.Pool.Exec(ctx, `DELETE FROM route_subscriptions WHERE id=$1 AND user_id=$2`, id, userID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return domainerrors.ErrNotFound
	}
	return nil
}

func (r *EngageRepo) MatchRouteUsers(ctx context.Context, o *entity.Order, exclude uuid.UUID, limit int) ([]uuid.UUID, error) {
	q := `SELECT DISTINCT s.user_id
		FROM route_subscriptions s
		JOIN users u ON u.id = s.user_id
		WHERE s.is_active
		  AND u.deleted_at IS NULL AND u.status <> 'blocked'
		  AND (s.from_country = '' OR s.from_country = $1)
		  AND (s.from_region  = '' OR s.from_region  = $2)
		  AND (s.to_country   = '' OR s.to_country   = $3)
		  AND (s.to_region    = '' OR s.to_region    = $4)
		  AND (s.vehicle_type = '' OR s.vehicle_type = $5)
		  AND s.user_id <> $6
		LIMIT $7`
	rows, err := r.db.Pool.Query(ctx, q, o.FromCountry, o.FromRegion, o.ToCountry, o.ToRegion,
		string(o.VehicleTypeReq), exclude, limit)
	if err != nil {
		return nil, fmt.Errorf("EngageRepo.MatchRouteUsers: %w", err)
	}
	return scanUUIDs(rows)
}

func (r *EngageRepo) UsersWithRoutes(ctx context.Context) ([]uuid.UUID, error) {
	rows, err := r.db.Pool.Query(ctx, `SELECT DISTINCT s.user_id FROM route_subscriptions s
		JOIN users u ON u.id = s.user_id
		WHERE s.is_active AND u.deleted_at IS NULL AND u.status <> 'blocked'`)
	if err != nil {
		return nil, err
	}
	return scanUUIDs(rows)
}

func (r *EngageRepo) CountOpenForUser(ctx context.Context, userID uuid.UUID, since time.Time) (int, error) {
	var n int
	err := r.db.Pool.QueryRow(ctx, `SELECT COUNT(DISTINCT o.id)
		FROM orders o
		JOIN route_subscriptions s ON s.user_id = $1 AND s.is_active
		WHERE o.status = 'searching' AND o.created_at >= $2 AND o.customer_id <> $1
		  AND (s.from_country = '' OR s.from_country = o.from_country)
		  AND (s.from_region  = '' OR s.from_region  = o.from_region)
		  AND (s.to_country   = '' OR s.to_country   = o.to_country)
		  AND (s.to_region    = '' OR s.to_region    = o.to_region)
		  AND (s.vehicle_type = '' OR s.vehicle_type = o.vehicle_type_req::text)`, userID, since).Scan(&n)
	return n, err
}

func (r *EngageRepo) SearchingOrders(ctx context.Context, fromRegions []string, limit int) ([]*entity.Order, error) {
	if len(fromRegions) == 0 {
		return nil, nil
	}
	q := `SELECT ` + orderColumns + ` FROM orders
		WHERE status = 'searching' AND from_region = ANY($1)
		ORDER BY created_at DESC LIMIT $2`
	rows, err := r.db.Pool.Query(ctx, q, fromRegions, limit)
	if err != nil {
		return nil, fmt.Errorf("EngageRepo.SearchingOrders: %w", err)
	}
	defer rows.Close()
	var out []*entity.Order
	for rows.Next() {
		o, err := scanOrder(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

func (r *EngageRepo) CompletedTrips(ctx context.Context, driverIDs []uuid.UUID, since time.Time) ([]entity.TripEarning, error) {
	if len(driverIDs) == 0 {
		return nil, nil
	}
	// Время завершения — из журнала статусов; для старых заявок без записи — updated_at.
	q := `SELECT o.id, o.assigned_driver_id, o.from_country, o.from_region, o.to_country, o.to_region,
			COALESCE(o.total_cost, 0)::float8,
			COALESCE((SELECT l.changed_at FROM order_status_log l
			          WHERE l.order_id = o.id AND l.to_status = 'completed'
			          ORDER BY l.changed_at DESC LIMIT 1), o.updated_at) AS done_at
		FROM orders o
		WHERE o.assigned_driver_id = ANY($1) AND o.status = 'completed'
		  AND o.updated_at >= $2
		ORDER BY done_at DESC`
	rows, err := r.db.Pool.Query(ctx, q, driverIDs, since)
	if err != nil {
		return nil, fmt.Errorf("EngageRepo.CompletedTrips: %w", err)
	}
	defer rows.Close()
	var out []entity.TripEarning
	for rows.Next() {
		var t entity.TripEarning
		if err := rows.Scan(&t.OrderID, &t.DriverID, &t.FromCountry, &t.FromRegion, &t.ToCountry, &t.ToRegion,
			&t.Amount, &t.CompletedAt); err != nil {
			return nil, err
		}
		if !t.CompletedAt.Before(since) {
			out = append(out, t)
		}
	}
	return out, rows.Err()
}

func (r *EngageRepo) CustomerOrders(ctx context.Context, customerID uuid.UUID, since time.Time) ([]entity.CustomerOrderRow, error) {
	q := `SELECT id, status::text, from_country, from_region, to_country, to_region, vehicle_type_req::text,
			weight_kg::float8, volume_m3::float8, cargo_description, COALESCE(total_cost, 0)::float8,
			assigned_driver_id, created_at
		FROM orders WHERE customer_id = $1 AND created_at >= $2 ORDER BY created_at DESC`
	rows, err := r.db.Pool.Query(ctx, q, customerID, since)
	if err != nil {
		return nil, fmt.Errorf("EngageRepo.CustomerOrders: %w", err)
	}
	defer rows.Close()
	var out []entity.CustomerOrderRow
	for rows.Next() {
		var c entity.CustomerOrderRow
		var st string
		if err := rows.Scan(&c.OrderID, &st, &c.FromCountry, &c.FromRegion, &c.ToCountry, &c.ToRegion, &c.VehicleType,
			&c.WeightKg, &c.VolumeM3, &c.CargoDesc, &c.TotalCost, &c.DriverID, &c.CreatedAt); err != nil {
			return nil, err
		}
		c.Status = entity.OrderStatus(st)
		out = append(out, c)
	}
	return out, rows.Err()
}

func (r *EngageRepo) DriversWorkedWith(ctx context.Context, customerID uuid.UUID) (map[uuid.UUID]int, error) {
	rows, err := r.db.Pool.Query(ctx, `SELECT assigned_driver_id, COUNT(*) FROM orders
		WHERE customer_id = $1 AND status = 'completed' AND assigned_driver_id IS NOT NULL
		GROUP BY assigned_driver_id`, customerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[uuid.UUID]int{}
	for rows.Next() {
		var id uuid.UUID
		var n int
		if err := rows.Scan(&id, &n); err != nil {
			return nil, err
		}
		out[id] = n
	}
	return out, rows.Err()
}

func (r *EngageRepo) ListFavorites(ctx context.Context, customerID uuid.UUID) ([]*entity.FavoriteDriver, error) {
	rows, err := r.db.Pool.Query(ctx, `SELECT f.driver_id, d.user_id, u.full_name, u.phone, f.created_at
		FROM favorite_drivers f
		JOIN driver_profiles d ON d.id = f.driver_id
		JOIN users u ON u.id = d.user_id
		WHERE f.customer_id = $1 AND u.deleted_at IS NULL
		ORDER BY f.created_at DESC`, customerID)
	if err != nil {
		return nil, fmt.Errorf("EngageRepo.ListFavorites: %w", err)
	}
	defer rows.Close()
	var out []*entity.FavoriteDriver
	for rows.Next() {
		var f entity.FavoriteDriver
		if err := rows.Scan(&f.DriverID, &f.UserID, &f.FullName, &f.Phone, &f.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, &f)
	}
	return out, rows.Err()
}

func (r *EngageRepo) AddFavorite(ctx context.Context, customerID, driverID uuid.UUID) error {
	_, err := r.db.Pool.Exec(ctx, `INSERT INTO favorite_drivers (customer_id, driver_id) VALUES ($1,$2)
		ON CONFLICT DO NOTHING`, customerID, driverID)
	return err
}

func (r *EngageRepo) RemoveFavorite(ctx context.Context, customerID, driverID uuid.UUID) error {
	_, err := r.db.Pool.Exec(ctx, `DELETE FROM favorite_drivers WHERE customer_id=$1 AND driver_id=$2`, customerID, driverID)
	return err
}

func (r *EngageRepo) FavoriteDriverUserIDs(ctx context.Context, customerID uuid.UUID) ([]uuid.UUID, error) {
	rows, err := r.db.Pool.Query(ctx, `SELECT d.user_id FROM favorite_drivers f
		JOIN driver_profiles d ON d.id = f.driver_id
		JOIN users u ON u.id = d.user_id
		WHERE f.customer_id = $1 AND u.deleted_at IS NULL AND u.status <> 'blocked'`, customerID)
	if err != nil {
		return nil, err
	}
	return scanUUIDs(rows)
}

func (r *EngageRepo) GetEngagement(ctx context.Context, userID uuid.UUID) (*entity.Engagement, error) {
	var e entity.Engagement
	err := r.db.Pool.QueryRow(ctx, `SELECT user_id, weekly_goal_uzs::float8, digest_enabled, digest_sent_on, board_alerts
		FROM user_engagement WHERE user_id=$1`, userID).Scan(&e.UserID, &e.WeeklyGoalUZS, &e.DigestEnabled, &e.DigestSentOn, &e.BoardAlerts)
	if errors.Is(err, pgx.ErrNoRows) {
		return &entity.Engagement{UserID: userID, DigestEnabled: true, BoardAlerts: true}, nil
	}
	if err != nil {
		return nil, err
	}
	return &e, nil
}

func (r *EngageRepo) SetWeeklyGoal(ctx context.Context, userID uuid.UUID, goal float64) error {
	_, err := r.db.Pool.Exec(ctx, `INSERT INTO user_engagement (user_id, weekly_goal_uzs) VALUES ($1,$2)
		ON CONFLICT (user_id) DO UPDATE SET weekly_goal_uzs = EXCLUDED.weekly_goal_uzs, updated_at = NOW()`, userID, goal)
	return err
}

func (r *EngageRepo) SetDigestEnabled(ctx context.Context, userID uuid.UUID, on bool) error {
	_, err := r.db.Pool.Exec(ctx, `INSERT INTO user_engagement (user_id, digest_enabled) VALUES ($1,$2)
		ON CONFLICT (user_id) DO UPDATE SET digest_enabled = EXCLUDED.digest_enabled, updated_at = NOW()`, userID, on)
	return err
}

func (r *EngageRepo) SetBoardAlerts(ctx context.Context, userID uuid.UUID, on bool) error {
	_, err := r.db.Pool.Exec(ctx, `INSERT INTO user_engagement (user_id, board_alerts) VALUES ($1,$2)
		ON CONFLICT (user_id) DO UPDATE SET board_alerts = EXCLUDED.board_alerts, updated_at = NOW()`, userID, on)
	return err
}

func (r *EngageRepo) NewBoardCargo(ctx context.Context, since time.Time, limit int) ([]*entity.BoardAd, error) {
	if limit <= 0 || limit > 2000 {
		limit = 500
	}
	rows, err := r.db.Pool.Query(ctx, `SELECT id, COALESCE(from_country,''), COALESCE(from_region,''),
			COALESCE(to_country,''), COALESCE(to_region,''), COALESCE(cargo_desc,''), weight_kg,
			COALESCE(vehicle_type,''), COALESCE(price_text,''), COALESCE(contact_phone,''), created_at
		FROM board_ads
		WHERE kind = $1 AND created_at > $2
		ORDER BY created_at ASC LIMIT $3`, entity.BoardKindCargo, since, limit)
	if err != nil {
		return nil, fmt.Errorf("EngageRepo.NewBoardCargo: %w", err)
	}
	defer rows.Close()
	var out []*entity.BoardAd
	for rows.Next() {
		a := &entity.BoardAd{Kind: entity.BoardKindCargo}
		if err := rows.Scan(&a.ID, &a.FromCountry, &a.FromRegion, &a.ToCountry, &a.ToRegion, &a.CargoDesc,
			&a.WeightKg, &a.VehicleType, &a.PriceText, &a.ContactPhone, &a.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (r *EngageRepo) MatchRouteUsersForAd(ctx context.Context, a *entity.BoardAd, limit int) ([]uuid.UUID, error) {
	// Пустой кузов в объявлении (ИИ не распознал) не отсекает подписки с кузовом:
	// лучше показать лишний груз, чем потерять подходящий.
	q := `SELECT DISTINCT s.user_id
		FROM route_subscriptions s
		JOIN users u ON u.id = s.user_id
		LEFT JOIN user_engagement ue ON ue.user_id = s.user_id
		WHERE s.is_active
		  AND u.role = 'driver'
		  AND u.deleted_at IS NULL AND u.status <> 'blocked'
		  AND COALESCE(ue.board_alerts, TRUE)
		  AND (s.from_country = '' OR s.from_country = $1)
		  AND (s.from_region  = '' OR s.from_region  = $2)
		  AND (s.to_country   = '' OR s.to_country   = $3)
		  AND (s.to_region    = '' OR s.to_region    = $4)
		  AND (s.vehicle_type = '' OR $5 = '' OR s.vehicle_type = $5)
		LIMIT $6`
	rows, err := r.db.Pool.Query(ctx, q, a.FromCountry, a.FromRegion, a.ToCountry, a.ToRegion, a.VehicleType, limit)
	if err != nil {
		return nil, fmt.Errorf("EngageRepo.MatchRouteUsersForAd: %w", err)
	}
	return scanUUIDs(rows)
}

func (r *EngageRepo) DriverTrust(ctx context.Context, driverID uuid.UUID) (entity.DriverTrust, error) {
	var t entity.DriverTrust
	err := r.db.Pool.QueryRow(ctx, `SELECT
			EXISTS (SELECT 1 FROM driver_documents d WHERE d.driver_id = $1 AND d.doc_type = 'license'
				AND d.status = 'verified' AND (d.expiry_date IS NULL OR d.expiry_date >= CURRENT_DATE)),
			(SELECT COUNT(*) FROM orders o WHERE o.assigned_driver_id = $1 AND o.status = 'completed')`,
		driverID).Scan(&t.Verified, &t.Trips)
	return t, err
}

func (r *EngageRepo) CountOnlineNear(ctx context.Context, lat, lng, radiusKm float64, fresh time.Duration) (int, error) {
	var n int
	err := r.db.Pool.QueryRow(ctx, `SELECT COUNT(*) FROM driver_profiles dp
		JOIN users u ON u.id = dp.user_id
		JOIN LATERAL (SELECT lat, lng, created_at FROM geo_snapshots gs WHERE gs.driver_id = dp.id
			ORDER BY created_at DESC LIMIT 1) g ON true
		WHERE u.status = 'active' AND u.deleted_at IS NULL AND g.created_at > $3
		  AND 6371 * acos(LEAST(1, GREATEST(-1, cos(radians($1)) * cos(radians(g.lat)) *
		      cos(radians(g.lng) - radians($2)) + sin(radians($1)) * sin(radians(g.lat))))) <= $4`,
		lat, lng, time.Now().Add(-fresh), radiusKm).Scan(&n)
	return n, err
}

func (r *EngageRepo) MedianAcceptMinutes(ctx context.Context, region string, since time.Time) (float64, int, error) {
	var med *float64
	var n int
	err := r.db.Pool.QueryRow(ctx, `SELECT
			percentile_cont(0.5) WITHIN GROUP (ORDER BY EXTRACT(EPOCH FROM (l.changed_at - o.created_at)) / 60),
			COUNT(*)
		FROM orders o
		JOIN LATERAL (SELECT changed_at FROM order_status_log s WHERE s.order_id = o.id AND s.to_status = 'driver_picked'
			ORDER BY changed_at LIMIT 1) l ON true
		WHERE o.created_at >= $1 AND ($2 = '' OR o.from_region = $2) AND l.changed_at >= o.created_at`,
		since, region).Scan(&med, &n)
	if err != nil || med == nil {
		return 0, n, err
	}
	return *med, n, nil
}

func (r *EngageRepo) ListDocuments(ctx context.Context, status string, limit int) ([]entity.AdminDocument, error) {
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	rows, err := r.db.Pool.Query(ctx, `SELECT d.id, d.driver_id, d.doc_type, d.doc_number, d.expiry_date, d.file_url,
			d.status, d.created_at, d.updated_at, u.id, COALESCE(u.full_name,''), COALESCE(u.phone,'')
		FROM driver_documents d
		JOIN driver_profiles dp ON dp.id = d.driver_id
		JOIN users u ON u.id = dp.user_id
		WHERE ($1 = '' OR d.status = $1) AND u.deleted_at IS NULL
		ORDER BY d.created_at DESC LIMIT $2`, status, limit)
	if err != nil {
		return nil, fmt.Errorf("EngageRepo.ListDocuments: %w", err)
	}
	defer rows.Close()
	var out []entity.AdminDocument
	for rows.Next() {
		var a entity.AdminDocument
		if err := rows.Scan(&a.ID, &a.DriverID, &a.DocType, &a.DocNumber, &a.ExpiryDate, &a.FileURL, &a.Status,
			&a.CreatedAt, &a.UpdatedAt, &a.DriverUserID, &a.DriverName, &a.DriverPhone); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (r *EngageRepo) SetDocumentStatus(ctx context.Context, id uuid.UUID, status string) (uuid.UUID, string, error) {
	var userID uuid.UUID
	var docType string
	err := r.db.Pool.QueryRow(ctx, `UPDATE driver_documents d SET status = $2, updated_at = NOW()
		FROM driver_profiles dp WHERE d.id = $1 AND dp.id = d.driver_id
		RETURNING dp.user_id, d.doc_type`, id, status).Scan(&userID, &docType)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, "", domainerrors.ErrNotFound
	}
	return userID, docType, err
}

func (r *EngageRepo) ClaimDigest(ctx context.Context, userID uuid.UUID, day time.Time) (bool, error) {
	tag, err := r.db.Pool.Exec(ctx, `UPDATE user_engagement SET digest_sent_on = $2::date
		WHERE user_id = $1 AND digest_enabled AND (digest_sent_on IS NULL OR digest_sent_on < $2::date)`,
		userID, day.Format("2006-01-02"))
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

func scanUUIDs(rows pgx.Rows) ([]uuid.UUID, error) {
	defer rows.Close()
	var out []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}
