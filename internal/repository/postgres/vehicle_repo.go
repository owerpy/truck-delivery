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

type VehicleRepo struct{ db *DB }

func NewVehicleRepo(db *DB) *VehicleRepo { return &VehicleRepo{db: db} }

func (r *VehicleRepo) Create(ctx context.Context, v *entity.Vehicle) error {
	q := `INSERT INTO vehicles (id, driver_id, fleet_id, plate_number, model, type, capacity_kg, volume_m3, is_available, created_at, updated_at)
	      VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`
	_, err := r.db.Pool.Exec(ctx, q,
		v.ID, v.DriverID, v.FleetID, v.PlateNumber, v.Model,
		v.Type, v.CapacityKg, v.VolumeM3, v.IsAvailable,
		v.CreatedAt, v.UpdatedAt,
	)
	return err
}

func (r *VehicleRepo) GetByID(ctx context.Context, id uuid.UUID) (*entity.Vehicle, error) {
	q := `SELECT id, driver_id, fleet_id, plate_number, model, type, capacity_kg, volume_m3, is_available, created_at, updated_at
	      FROM vehicles WHERE id=$1`
	return r.scan(r.db.Pool.QueryRow(ctx, q, id))
}

// GetByPlate — поиск машины по гос-номеру (ключ связывания владелец↔водитель).
func (r *VehicleRepo) GetByPlate(ctx context.Context, plate string) (*entity.Vehicle, error) {
	q := `SELECT id, driver_id, fleet_id, plate_number, model, type, capacity_kg, volume_m3, is_available, created_at, updated_at
	      FROM vehicles WHERE plate_number=$1`
	return r.scan(r.db.Pool.QueryRow(ctx, q, plate))
}

func (r *VehicleRepo) GetByDriverID(ctx context.Context, driverID uuid.UUID) ([]*entity.Vehicle, error) {
	q := `SELECT id, driver_id, fleet_id, plate_number, model, type, capacity_kg, volume_m3, is_available, created_at, updated_at
	      FROM vehicles WHERE driver_id=$1 ORDER BY created_at DESC`
	rows, err := r.db.Pool.Query(ctx, q, driverID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []*entity.Vehicle
	for rows.Next() {
		v, err := r.scan(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, v)
	}
	return list, nil
}

// GetByDriverIDs — машины по списку водителей ОДНИМ запросом
// (карта driverID→[]Vehicle), чтобы не дёргать БД на каждого водителя.
func (r *VehicleRepo) GetByDriverIDs(ctx context.Context, driverIDs []uuid.UUID) (map[uuid.UUID][]*entity.Vehicle, error) {
	out := make(map[uuid.UUID][]*entity.Vehicle)
	if len(driverIDs) == 0 {
		return out, nil
	}
	q := `SELECT id, driver_id, fleet_id, plate_number, model, type, capacity_kg, volume_m3, is_available, created_at, updated_at
	      FROM vehicles WHERE driver_id = ANY($1) ORDER BY created_at DESC`
	rows, err := r.db.Pool.Query(ctx, q, driverIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		v, err := r.scan(rows)
		if err != nil {
			return nil, err
		}
		if v.DriverID != nil {
			out[*v.DriverID] = append(out[*v.DriverID], v)
		}
	}
	return out, rows.Err()
}

func (r *VehicleRepo) Update(ctx context.Context, v *entity.Vehicle) error {
	q := `UPDATE vehicles SET driver_id=$2, fleet_id=$3, plate_number=$4, model=$5, type=$6,
	             capacity_kg=$7, volume_m3=$8, is_available=$9, updated_at=NOW()
	      WHERE id=$1`
	_, err := r.db.Pool.Exec(ctx, q,
		v.ID, v.DriverID, v.FleetID, v.PlateNumber, v.Model, v.Type,
		v.CapacityKg, v.VolumeM3, v.IsAvailable)
	return err
}

func (r *VehicleRepo) scan(row pgx.Row) (*entity.Vehicle, error) {
	var v entity.Vehicle
	err := row.Scan(
		&v.ID, &v.DriverID, &v.FleetID, &v.PlateNumber, &v.Model,
		&v.Type, &v.CapacityKg, &v.VolumeM3, &v.IsAvailable,
		&v.CreatedAt, &v.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domainerrors.ErrNotFound
		}
		return nil, fmt.Errorf("VehicleRepo.scan: %w", err)
	}
	return &v, nil
}
