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

// ─── OTP ─────────────────────────────────────────────────────────────────────

type OTPRepo struct{ db *DB }

func NewOTPRepo(db *DB) *OTPRepo { return &OTPRepo{db: db} }

func (r *OTPRepo) Create(ctx context.Context, o *entity.OTP) error {
	q := `INSERT INTO otps (id, phone, code, channel, is_used, expires_at, created_at)
	      VALUES ($1,$2,$3,$4,$5,$6,$7)`
	_, err := r.db.Pool.Exec(ctx, q, o.ID, o.Phone, o.Code, o.Channel, o.IsUsed, o.ExpiresAt, o.CreatedAt)
	return err
}

func (r *OTPRepo) GetLatestByPhone(ctx context.Context, phone string) (*entity.OTP, error) {
	q := `SELECT id, phone, code, channel, is_used, expires_at, created_at
	      FROM otps WHERE phone=$1 ORDER BY created_at DESC LIMIT 1`
	var o entity.OTP
	err := r.db.Pool.QueryRow(ctx, q, phone).Scan(
		&o.ID, &o.Phone, &o.Code, &o.Channel, &o.IsUsed, &o.ExpiresAt, &o.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domainerrors.ErrNotFound
		}
		return nil, err
	}
	return &o, nil
}

func (r *OTPRepo) MarkUsed(ctx context.Context, id uuid.UUID) error {
	_, err := r.db.Pool.Exec(ctx, `UPDATE otps SET is_used=TRUE WHERE id=$1`, id)
	return err
}

func (r *OTPRepo) DeleteExpired(ctx context.Context, before time.Time) error {
	_, err := r.db.Pool.Exec(ctx, `DELETE FROM otps WHERE expires_at < $1`, before)
	return err
}

// ─── Geolocation ─────────────────────────────────────────────────────────────

type GeoRepo struct{ db *DB }

func NewGeoRepo(db *DB) *GeoRepo { return &GeoRepo{db: db} }

func (r *GeoRepo) SaveSnapshot(ctx context.Context, s *entity.LocationSnapshot) error {
	q := `INSERT INTO geo_snapshots (id, driver_id, order_id, lat, lng, accuracy, created_at)
	      VALUES ($1,$2,$3,$4,$5,$6,$7)`
	_, err := r.db.Pool.Exec(ctx, q, s.ID, s.DriverID, s.OrderID, s.Lat, s.Lng, s.Accuracy, s.CreatedAt)
	return err
}

// DeleteOlderThan — удаляет старые точки трека (гигиена БД: таблица растёт быстро).
func (r *GeoRepo) DeleteOlderThan(ctx context.Context, before time.Time) error {
	_, err := r.db.Pool.Exec(ctx, `DELETE FROM geo_snapshots WHERE created_at < $1`, before)
	return err
}

// GetStaleActiveDrivers — водители с активным рейсом, от которых нет точек
// дольше staleAfter (для воркера пробуждения). Только с непустым FCM-токеном.
func (r *GeoRepo) GetStaleActiveDrivers(ctx context.Context, staleAfter time.Duration) ([]entity.StaleDriver, error) {
	q := `
	SELECT o.id, dp.user_id, u.fcm_token
	FROM orders o
	JOIN driver_profiles dp ON dp.id = o.assigned_driver_id
	JOIN users u ON u.id = dp.user_id
	LEFT JOIN LATERAL (
		SELECT created_at FROM geo_snapshots gs
		WHERE gs.driver_id = dp.id
		ORDER BY created_at DESC LIMIT 1
	) lg ON true
	WHERE o.status IN ('driver_picked','to_pickup','arrived_pickup','loading','in_progress')
	  AND u.fcm_token <> ''
	  AND (lg.created_at IS NULL OR lg.created_at < $1)`
	rows, err := r.db.Pool.Query(ctx, q, time.Now().Add(-staleAfter))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []entity.StaleDriver
	for rows.Next() {
		var d entity.StaleDriver
		if err := rows.Scan(&d.OrderID, &d.UserID, &d.FCMToken); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// GetAllRecentLocations — последняя точка КАЖДОГО водителя, кто слал координаты
// после `since` (активные траки). Для карты всех машин у админа.
func (r *GeoRepo) GetAllRecentLocations(ctx context.Context, since time.Time) ([]*entity.LocationSnapshot, error) {
	q := `SELECT DISTINCT ON (driver_id) id, driver_id, order_id, lat, lng, accuracy, created_at
	      FROM geo_snapshots
	      WHERE created_at > $1
	      ORDER BY driver_id, created_at DESC`
	rows, err := r.db.Pool.Query(ctx, q, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*entity.LocationSnapshot
	for rows.Next() {
		s, err := r.scanSnapshot(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (r *GeoRepo) GetLatestByDriverID(ctx context.Context, driverID uuid.UUID) (*entity.LocationSnapshot, error) {
	q := `SELECT id, driver_id, order_id, lat, lng, accuracy, created_at
	      FROM geo_snapshots WHERE driver_id=$1 ORDER BY created_at DESC LIMIT 1`
	return r.scanSnapshot(r.db.Pool.QueryRow(ctx, q, driverID))
}

func (r *GeoRepo) GetLatestByOrderID(ctx context.Context, orderID uuid.UUID) (*entity.LocationSnapshot, error) {
	q := `SELECT id, driver_id, order_id, lat, lng, accuracy, created_at
	      FROM geo_snapshots WHERE order_id=$1 ORDER BY created_at DESC LIMIT 1`
	return r.scanSnapshot(r.db.Pool.QueryRow(ctx, q, orderID))
}

func (r *GeoRepo) scanSnapshot(row pgx.Row) (*entity.LocationSnapshot, error) {
	var s entity.LocationSnapshot
	err := row.Scan(&s.ID, &s.DriverID, &s.OrderID, &s.Lat, &s.Lng, &s.Accuracy, &s.CreatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domainerrors.ErrNotFound
		}
		return nil, fmt.Errorf("scanSnapshot: %w", err)
	}
	return &s, nil
}
