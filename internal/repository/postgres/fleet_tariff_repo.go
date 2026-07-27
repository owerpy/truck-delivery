package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/truck-delivery/platform/internal/domain/entity"
	domainerrors "github.com/truck-delivery/platform/internal/domain/errors"
)

// ─── Fleet ────────────────────────────────────────────────────────────────────

type FleetRepo struct{ db *DB }

func NewFleetRepo(db *DB) *FleetRepo { return &FleetRepo{db: db} }

func (r *FleetRepo) Create(ctx context.Context, f *entity.Fleet) error {
	q := `INSERT INTO fleets (id, owner_id, name, description, is_active, created_at, updated_at)
	      VALUES ($1,$2,$3,$4,$5,$6,$7)`
	_, err := r.db.Pool.Exec(ctx, q,
		f.ID, f.OwnerID, f.Name, f.Description, f.IsActive, f.CreatedAt, f.UpdatedAt,
	)
	return err
}

func (r *FleetRepo) GetByID(ctx context.Context, id uuid.UUID) (*entity.Fleet, error) {
	q := `SELECT id, owner_id, name, description, is_active, created_at, updated_at FROM fleets WHERE id=$1`
	return r.scanFleet(r.db.Pool.QueryRow(ctx, q, id))
}

func (r *FleetRepo) GetByOwnerID(ctx context.Context, ownerID uuid.UUID) (*entity.Fleet, error) {
	q := `SELECT id, owner_id, name, description, is_active, created_at, updated_at FROM fleets WHERE owner_id=$1`
	return r.scanFleet(r.db.Pool.QueryRow(ctx, q, ownerID))
}

func (r *FleetRepo) AddDriver(ctx context.Context, m *entity.FleetMember) error {
	q := `INSERT INTO fleet_members (id, fleet_id, driver_id, joined_at) VALUES ($1,$2,$3,$4)`
	_, err := r.db.Pool.Exec(ctx, q, m.ID, m.FleetID, m.DriverID, m.JoinedAt)
	if err != nil {
		return err
	}
	// Привязываем fleet_id к профилю водителя
	_, err = r.db.Pool.Exec(ctx,
		`UPDATE driver_profiles SET fleet_id=$1 WHERE id=$2`,
		m.FleetID, m.DriverID,
	)
	return err
}

func (r *FleetRepo) AddVehicle(ctx context.Context, m *entity.FleetMember) error {
	q := `INSERT INTO fleet_members (id, fleet_id, vehicle_id, joined_at) VALUES ($1,$2,$3,$4)`
	_, err := r.db.Pool.Exec(ctx, q, m.ID, m.FleetID, m.VehicleID, m.JoinedAt)
	if err != nil {
		return err
	}
	_, err = r.db.Pool.Exec(ctx,
		`UPDATE vehicles SET fleet_id=$1 WHERE id=$2`,
		m.FleetID, m.VehicleID,
	)
	return err
}

// RemoveDriver — убирает водителя из состава автопарка и снимает привязки
// (его профиль и его машины становятся независимыми).
func (r *FleetRepo) RemoveDriver(ctx context.Context, fleetID, driverID uuid.UUID) error {
	if _, err := r.db.Pool.Exec(ctx,
		`DELETE FROM fleet_members WHERE fleet_id=$1 AND driver_id=$2`,
		fleetID, driverID); err != nil {
		return err
	}
	if _, err := r.db.Pool.Exec(ctx,
		`UPDATE driver_profiles SET fleet_id=NULL WHERE id=$1 AND fleet_id=$2`,
		driverID, fleetID); err != nil {
		return err
	}
	_, err := r.db.Pool.Exec(ctx,
		`UPDATE vehicles SET fleet_id=NULL WHERE driver_id=$1 AND fleet_id=$2`,
		driverID, fleetID)
	return err
}

func (r *FleetRepo) GetDrivers(ctx context.Context, fleetID uuid.UUID) ([]*entity.DriverProfile, error) {
	q := `SELECT dp.id, dp.user_id, dp.license_no, dp.status, dp.fleet_id, dp.created_at, dp.updated_at
	      FROM driver_profiles dp
	      JOIN fleet_members fm ON fm.driver_id = dp.id
	      WHERE fm.fleet_id = $1`
	rows, err := r.db.Pool.Query(ctx, q, fleetID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []*entity.DriverProfile
	for rows.Next() {
		var p entity.DriverProfile
		if err := rows.Scan(&p.ID, &p.UserID, &p.LicenseNo, &p.Status, &p.FleetID, &p.CreatedAt, &p.UpdatedAt); err != nil {
			return nil, err
		}
		list = append(list, &p)
	}
	return list, nil
}

func (r *FleetRepo) GetVehicles(ctx context.Context, fleetID uuid.UUID) ([]*entity.Vehicle, error) {
	// Машины парка: либо привязаны напрямую (fleet_id — добавлены владельцем,
	// возможно без водителя), либо принадлежат водителю-члену парка.
	q := `SELECT DISTINCT v.id, v.driver_id, v.fleet_id, v.plate_number, v.model,
	             v.type, v.capacity_kg, v.volume_m3, v.is_available, v.created_at, v.updated_at
	      FROM vehicles v
	      LEFT JOIN fleet_members fm ON fm.driver_id = v.driver_id
	      WHERE v.fleet_id = $1 OR fm.fleet_id = $1
	      ORDER BY v.created_at DESC`
	rows, err := r.db.Pool.Query(ctx, q, fleetID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	vr := NewVehicleRepo(r.db)
	var list []*entity.Vehicle
	for rows.Next() {
		v, err := vr.scan(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, v)
	}
	return list, nil
}

func (r *FleetRepo) scanFleet(row pgx.Row) (*entity.Fleet, error) {
	var f entity.Fleet
	err := row.Scan(&f.ID, &f.OwnerID, &f.Name, &f.Description, &f.IsActive, &f.CreatedAt, &f.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domainerrors.ErrNotFound
		}
		return nil, fmt.Errorf("FleetRepo.scan: %w", err)
	}
	return &f, nil
}

// ─── Tariff ───────────────────────────────────────────────────────────────────

type TariffRepo struct{ db *DB }

func NewTariffRepo(db *DB) *TariffRepo { return &TariffRepo{db: db} }

func (r *TariffRepo) Create(ctx context.Context, t *entity.Tariff) error {
	q := `INSERT INTO tariffs (id, from_region, to_region, vehicle_type, base_price_uzs, price_per_km_uzs, is_active, created_at, updated_at)
	      VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`
	_, err := r.db.Pool.Exec(ctx, q,
		t.ID, t.FromRegion, t.ToRegion, t.VehicleType,
		t.BasePriceUZS, t.PricePerKmUZS, t.IsActive,
		t.CreatedAt, t.UpdatedAt,
	)
	return err
}

func (r *TariffRepo) GetByID(ctx context.Context, id uuid.UUID) (*entity.Tariff, error) {
	q := `SELECT id, from_region, to_region, vehicle_type, base_price_uzs, price_per_km_uzs, is_active, created_at, updated_at
	      FROM tariffs WHERE id=$1`
	return r.scan(r.db.Pool.QueryRow(ctx, q, id))
}

func (r *TariffRepo) GetByRoute(ctx context.Context, from, to string, vType entity.VehicleType) (*entity.Tariff, error) {
	q := `SELECT id, from_region, to_region, vehicle_type, base_price_uzs, price_per_km_uzs, is_active, created_at, updated_at
	      FROM tariffs WHERE from_region=$1 AND to_region=$2 AND vehicle_type=$3 AND is_active=TRUE`
	return r.scan(r.db.Pool.QueryRow(ctx, q, from, to, vType))
}

func (r *TariffRepo) Update(ctx context.Context, t *entity.Tariff) error {
	q := `UPDATE tariffs SET base_price_uzs=$2, price_per_km_uzs=$3, is_active=$4, updated_at=NOW() WHERE id=$1`
	_, err := r.db.Pool.Exec(ctx, q, t.ID, t.BasePriceUZS, t.PricePerKmUZS, t.IsActive)
	return err
}

func (r *TariffRepo) List(ctx context.Context) ([]*entity.Tariff, error) {
	q := `SELECT id, from_region, to_region, vehicle_type, base_price_uzs, price_per_km_uzs, is_active, created_at, updated_at
	      FROM tariffs ORDER BY from_region, to_region`
	rows, err := r.db.Pool.Query(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []*entity.Tariff
	for rows.Next() {
		t, err := r.scan(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, t)
	}
	return list, nil
}

func (r *TariffRepo) scan(row pgx.Row) (*entity.Tariff, error) {
	var t entity.Tariff
	err := row.Scan(
		&t.ID, &t.FromRegion, &t.ToRegion, &t.VehicleType,
		&t.BasePriceUZS, &t.PricePerKmUZS, &t.IsActive,
		&t.CreatedAt, &t.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domainerrors.ErrNotFound
		}
		return nil, fmt.Errorf("TariffRepo.scan: %w", err)
	}
	return &t, nil
}
