package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/truck-delivery/platform/internal/domain/entity"
	domainerrors "github.com/truck-delivery/platform/internal/domain/errors"
	"github.com/truck-delivery/platform/internal/domain/repository"
)

type DriverRepo struct{ db *DB }

func NewDriverRepo(db *DB) *DriverRepo { return &DriverRepo{db: db} }

func (r *DriverRepo) Create(ctx context.Context, p *entity.DriverProfile) error {
	q := `INSERT INTO driver_profiles (id, user_id, license_no, status, fleet_id, created_at, updated_at)
	      VALUES ($1,$2,$3,$4,$5,$6,$7)`
	_, err := r.db.Pool.Exec(ctx, q,
		p.ID, p.UserID, p.LicenseNo, p.Status, p.FleetID, p.CreatedAt, p.UpdatedAt,
	)
	return err
}

func (r *DriverRepo) GetByID(ctx context.Context, id uuid.UUID) (*entity.DriverProfile, error) {
	q := `SELECT id, user_id, license_no, status, fleet_id, created_at, updated_at
	      FROM driver_profiles WHERE id=$1`
	return r.scan(r.db.Pool.QueryRow(ctx, q, id))
}

func (r *DriverRepo) GetByUserID(ctx context.Context, userID uuid.UUID) (*entity.DriverProfile, error) {
	q := `SELECT id, user_id, license_no, status, fleet_id, created_at, updated_at
	      FROM driver_profiles WHERE user_id=$1`
	return r.scan(r.db.Pool.QueryRow(ctx, q, userID))
}

// GetByIDs — профили водителей по списку id ОДНИМ запросом (карта id→Profile).
func (r *DriverRepo) GetByIDs(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]*entity.DriverProfile, error) {
	out := make(map[uuid.UUID]*entity.DriverProfile)
	if len(ids) == 0 {
		return out, nil
	}
	q := `SELECT id, user_id, license_no, status, fleet_id, created_at, updated_at
	      FROM driver_profiles WHERE id = ANY($1)`
	rows, err := r.db.Pool.Query(ctx, q, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		d, err := r.scan(rows)
		if err != nil {
			return nil, err
		}
		out[d.ID] = d
	}
	return out, rows.Err()
}

func (r *DriverRepo) Update(ctx context.Context, p *entity.DriverProfile) error {
	q := `UPDATE driver_profiles SET status=$2, fleet_id=$3, updated_at=NOW() WHERE id=$1`
	_, err := r.db.Pool.Exec(ctx, q, p.ID, p.Status, p.FleetID)
	return err
}

// FindAvailable ищет доступных водителей рядом с точкой загрузки.
// Использует формулу Haversine прямо в SQL для сортировки по расстоянию.
func (r *DriverRepo) FindAvailable(ctx context.Context, f repository.DriverAvailableFilter) ([]*repository.DriverCandidate, error) {
	// 6371000 — радиус Земли в метрах
	q := `
		SELECT
			dp.id, dp.user_id, dp.license_no, dp.status, dp.fleet_id, dp.created_at, dp.updated_at,
			v.id, v.driver_id, v.fleet_id, v.plate_number, v.model,
			v.type, v.capacity_kg, v.volume_m3, v.is_available, v.created_at, v.updated_at,
			u.id, u.phone, u.full_name, u.company_name, u.role, u.user_type,
			u.region, u.status, u.is_verified, u.created_at, u.updated_at,
			COALESCE(
				6371000 * 2 * ASIN(SQRT(
					POWER(SIN(RADIANS((g.lat - $1) / 2)), 2) +
					COS(RADIANS($1)) * COS(RADIANS(g.lat)) *
					POWER(SIN(RADIANS((g.lng - $2) / 2)), 2)
				)), 999999999
			) AS distance_m,
			COALESCE(rat.avg_score, 0) AS avg_rating
		FROM driver_profiles dp
		JOIN users u ON u.id = dp.user_id
		JOIN vehicles v ON v.driver_id = dp.id
			AND v.type = $3
			AND v.capacity_kg >= $4
			AND v.volume_m3 >= $5
			AND v.is_available = TRUE
		LEFT JOIN LATERAL (
			SELECT lat, lng
			FROM geo_snapshots
			WHERE driver_id = dp.id
			ORDER BY created_at DESC
			LIMIT 1
		) g ON TRUE
		LEFT JOIN LATERAL (
			SELECT AVG(score) AS avg_score
			FROM ratings
			WHERE driver_id = dp.id
		) rat ON TRUE
		WHERE dp.status = 'available'
		  AND u.status = 'active'
		ORDER BY distance_m ASC, avg_rating DESC
		LIMIT $6
	`

	limit := f.Limit
	if limit <= 0 {
		limit = 10
	}

	rows, err := r.db.Pool.Query(ctx, q,
		f.LoadLat, f.LoadLng,
		f.VehicleType,
		f.WeightKg, f.VolumeM3,
		limit,
	)
	if err != nil {
		return nil, fmt.Errorf("DriverRepo.FindAvailable: %w", err)
	}
	defer rows.Close()

	var candidates []*repository.DriverCandidate
	for rows.Next() {
		var dp entity.DriverProfile
		var v entity.Vehicle
		var u entity.User
		var distM float64
		var rating float64

		err := rows.Scan(
			&dp.ID, &dp.UserID, &dp.LicenseNo, &dp.Status, &dp.FleetID, &dp.CreatedAt, &dp.UpdatedAt,
			&v.ID, &v.DriverID, &v.FleetID, &v.PlateNumber, &v.Model,
			&v.Type, &v.CapacityKg, &v.VolumeM3, &v.IsAvailable, &v.CreatedAt, &v.UpdatedAt,
			&u.ID, &u.Phone, &u.FullName, &u.CompanyName, &u.Role, &u.UserType,
			&u.Region, &u.Status, &u.IsVerified, &u.CreatedAt, &u.UpdatedAt,
			&distM, &rating,
		)
		if err != nil {
			return nil, fmt.Errorf("DriverRepo.FindAvailable scan: %w", err)
		}

		candidates = append(candidates, &repository.DriverCandidate{
			Driver:    &dp,
			Vehicle:   &v,
			User:      &u,
			DistanceM: distM,
			Rating:    rating,
		})
	}
	return candidates, nil
}

func (r *DriverRepo) scan(row pgx.Row) (*entity.DriverProfile, error) {
	var p entity.DriverProfile
	err := row.Scan(&p.ID, &p.UserID, &p.LicenseNo, &p.Status, &p.FleetID, &p.CreatedAt, &p.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domainerrors.ErrNotFound
		}
		return nil, fmt.Errorf("DriverRepo.scan: %w", err)
	}
	return &p, nil
}
