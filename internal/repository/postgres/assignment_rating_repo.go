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

// ─── Assignment ───────────────────────────────────────────────────────────────

type AssignmentRepo struct{ db *DB }

func NewAssignmentRepo(db *DB) *AssignmentRepo { return &AssignmentRepo{db: db} }

func (r *AssignmentRepo) Create(ctx context.Context, a *entity.Assignment) error {
	q := `INSERT INTO assignments (id, order_id, driver_id, vehicle_id, status, offered_at, created_at)
	      VALUES ($1,$2,$3,$4,$5,$6,$7)`
	_, err := r.db.Pool.Exec(ctx, q, a.ID, a.OrderID, a.DriverID, a.VehicleID, a.Status, a.OfferedAt, a.CreatedAt)
	return err
}

func (r *AssignmentRepo) GetByID(ctx context.Context, id uuid.UUID) (*entity.Assignment, error) {
	q := `SELECT id, order_id, driver_id, vehicle_id, status, offered_at, responded_at, created_at
	      FROM assignments WHERE id=$1`
	return r.scan(r.db.Pool.QueryRow(ctx, q, id))
}

func (r *AssignmentRepo) GetActiveByOrderID(ctx context.Context, orderID uuid.UUID) (*entity.Assignment, error) {
	q := `SELECT id, order_id, driver_id, vehicle_id, status, offered_at, responded_at, created_at
	      FROM assignments WHERE order_id=$1 AND status='pending'
	      ORDER BY created_at DESC LIMIT 1`
	return r.scan(r.db.Pool.QueryRow(ctx, q, orderID))
}

func (r *AssignmentRepo) Update(ctx context.Context, a *entity.Assignment) error {
	q := `UPDATE assignments SET status=$2, responded_at=$3 WHERE id=$1`
	_, err := r.db.Pool.Exec(ctx, q, a.ID, a.Status, a.RespondedAt)
	return err
}

func (r *AssignmentRepo) GetExpiredPending(ctx context.Context) ([]*entity.Assignment, error) {
	cutoff := time.Now().Add(-entity.OfferTimeoutSeconds * time.Second)
	q := `SELECT id, order_id, driver_id, vehicle_id, status, offered_at, responded_at, created_at
	      FROM assignments WHERE status='pending' AND offered_at < $1`
	rows, err := r.db.Pool.Query(ctx, q, cutoff)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []*entity.Assignment
	for rows.Next() {
		a, err := r.scan(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, a)
	}
	return list, nil
}

func (r *AssignmentRepo) CountRejectionsByOrder(ctx context.Context, orderID uuid.UUID) (int, error) {
	var count int
	err := r.db.Pool.QueryRow(ctx,
		`SELECT COUNT(*) FROM assignments WHERE order_id=$1 AND status IN ('rejected','expired')`,
		orderID,
	).Scan(&count)
	return count, err
}

func (r *AssignmentRepo) scan(row pgx.Row) (*entity.Assignment, error) {
	var a entity.Assignment
	err := row.Scan(&a.ID, &a.OrderID, &a.DriverID, &a.VehicleID,
		&a.Status, &a.OfferedAt, &a.RespondedAt, &a.CreatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domainerrors.ErrNotFound
		}
		return nil, fmt.Errorf("scanAssignment: %w", err)
	}
	return &a, nil
}

// ─── Rating ───────────────────────────────────────────────────────────────────

type RatingRepo struct{ db *DB }

func NewRatingRepo(db *DB) *RatingRepo { return &RatingRepo{db: db} }

func (r *RatingRepo) Create(ctx context.Context, rt *entity.Rating) error {
	q := `INSERT INTO ratings (id, order_id, driver_id, customer_id, score, comment, created_at)
	      VALUES ($1,$2,$3,$4,$5,$6,$7)`
	_, err := r.db.Pool.Exec(ctx, q, rt.ID, rt.OrderID, rt.DriverID, rt.CustomerID, rt.Score, rt.Comment, rt.CreatedAt)
	return err
}

func (r *RatingRepo) ExistsByOrderID(ctx context.Context, orderID uuid.UUID) (bool, error) {
	var exists bool
	err := r.db.Pool.QueryRow(ctx,
		`SELECT EXISTS(SELECT 1 FROM ratings WHERE order_id=$1)`, orderID,
	).Scan(&exists)
	return exists, err
}

func (r *RatingRepo) GetByOrderID(ctx context.Context, orderID uuid.UUID) (*entity.Rating, error) {
	q := `SELECT id, order_id, driver_id, customer_id, score, comment, created_at
	      FROM ratings WHERE order_id=$1`
	var rt entity.Rating
	err := r.db.Pool.QueryRow(ctx, q, orderID).Scan(
		&rt.ID, &rt.OrderID, &rt.DriverID, &rt.CustomerID, &rt.Score, &rt.Comment, &rt.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domainerrors.ErrNotFound
		}
		return nil, err
	}
	return &rt, nil
}

func (r *RatingRepo) GetSummaryByDriverID(ctx context.Context, driverID uuid.UUID) (*entity.DriverRatingSummary, error) {
	q := `SELECT COUNT(*), COALESCE(AVG(score),0) FROM ratings WHERE driver_id=$1`
	var s entity.DriverRatingSummary
	s.DriverID = driverID
	err := r.db.Pool.QueryRow(ctx, q, driverID).Scan(&s.TotalRatings, &s.Average)
	if err != nil {
		return nil, err
	}
	return &s, nil
}

// GetSummariesByDriverIDs — сводки рейтинга для списка водителей ОДНИМ запросом.
func (r *RatingRepo) GetSummariesByDriverIDs(ctx context.Context, driverIDs []uuid.UUID) (map[uuid.UUID]*entity.DriverRatingSummary, error) {
	out := make(map[uuid.UUID]*entity.DriverRatingSummary)
	if len(driverIDs) == 0 {
		return out, nil
	}
	q := `SELECT driver_id, COUNT(*), COALESCE(AVG(score),0)
	      FROM ratings WHERE driver_id = ANY($1) GROUP BY driver_id`
	rows, err := r.db.Pool.Query(ctx, q, driverIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var s entity.DriverRatingSummary
		if err := rows.Scan(&s.DriverID, &s.TotalRatings, &s.Average); err != nil {
			return nil, err
		}
		sc := s
		out[s.DriverID] = &sc
	}
	return out, rows.Err()
}

func (r *RatingRepo) GetByCustomer(ctx context.Context, customerID uuid.UUID) ([]*entity.Rating, error) {
	return r.listBy(ctx, "customer_id", customerID)
}

func (r *RatingRepo) GetByDriver(ctx context.Context, driverID uuid.UUID) ([]*entity.Rating, error) {
	return r.listBy(ctx, "driver_id", driverID)
}

func (r *RatingRepo) listBy(ctx context.Context, column string, id uuid.UUID) ([]*entity.Rating, error) {
	q := `SELECT id, order_id, driver_id, customer_id, score, comment, created_at
		FROM ratings WHERE ` + column + ` = $1 ORDER BY created_at DESC LIMIT 50`
	rows, err := r.db.Pool.Query(ctx, q, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []*entity.Rating
	for rows.Next() {
		var rt entity.Rating
		if err := rows.Scan(&rt.ID, &rt.OrderID, &rt.DriverID, &rt.CustomerID,
			&rt.Score, &rt.Comment, &rt.CreatedAt); err != nil {
			continue
		}
		result = append(result, &rt)
	}
	return result, nil
}
