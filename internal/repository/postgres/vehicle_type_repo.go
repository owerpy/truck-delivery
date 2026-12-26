package postgres

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/truck-delivery/platform/internal/domain/entity"
)

// VehicleTypeRepo — список машин, который ведут в админке.
type VehicleTypeRepo struct{ db *DB }

func NewVehicleTypeRepo(db *DB) *VehicleTypeRepo { return &VehicleTypeRepo{db: db} }

func (r *VehicleTypeRepo) List(ctx context.Context) ([]entity.VehicleSpec, error) {
	rows, err := r.db.Pool.Query(ctx, `
		SELECT code, name_ru, name_uz, name_en, capacity_kg, base_uzs, per_km_uzs, icon, by_weight, exact_only, words, hidden
		FROM vehicle_types ORDER BY sort_order, created_at, code`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []entity.VehicleSpec{}
	for rows.Next() {
		var v entity.VehicleSpec
		if err := rows.Scan(&v.Code, &v.NameRu, &v.NameUz, &v.NameEn, &v.CapacityKg, &v.BaseUZS, &v.PerKmUZS,
			&v.Icon, &v.ByWeight, &v.ExactOnly, &v.Words, &v.Hidden); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// Create добавляет машину в конец списка.
func (r *VehicleTypeRepo) Create(ctx context.Context, v entity.VehicleSpec) error {
	_, err := r.db.Pool.Exec(ctx, `
		INSERT INTO vehicle_types (code, name_ru, name_uz, name_en, capacity_kg, base_uzs, per_km_uzs, icon, by_weight, exact_only, words, sort_order)
		SELECT $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, COALESCE(MAX(sort_order), 0) + 1 FROM vehicle_types`,
		v.Code, v.NameRu, v.NameUz, v.NameEn, v.CapacityKg, v.BaseUZS, v.PerKmUZS, v.Icon, v.ByWeight, v.ExactOnly, v.Words)
	return err
}

func (r *VehicleTypeRepo) Update(ctx context.Context, v entity.VehicleSpec) error {
	return r.one(ctx, `
		UPDATE vehicle_types SET name_ru = $2, name_uz = $3, name_en = $4, capacity_kg = $5, base_uzs = $6, per_km_uzs = $7,
		       icon = $8, by_weight = $9, exact_only = $10, words = $11, updated_at = NOW() WHERE code = $1`,
		v.Code, v.NameRu, v.NameUz, v.NameEn, v.CapacityKg, v.BaseUZS, v.PerKmUZS, v.Icon, v.ByWeight, v.ExactOnly, v.Words)
}

func (r *VehicleTypeRepo) SetHidden(ctx context.Context, code string, hidden bool) error {
	return r.one(ctx, `UPDATE vehicle_types SET hidden = $2, updated_at = NOW() WHERE code = $1`, code, hidden)
}

// Reorder расставляет машины в переданном порядке.
func (r *VehicleTypeRepo) Reorder(ctx context.Context, codes []string) error {
	_, err := r.db.Pool.Exec(ctx, `
		UPDATE vehicle_types t SET sort_order = x.n, updated_at = NOW()
		FROM unnest($1::text[]) WITH ORDINALITY AS x(code, n) WHERE t.code = x.code`, codes)
	return err
}

func (r *VehicleTypeRepo) one(ctx context.Context, q string, args ...any) error {
	tag, err := r.db.Pool.Exec(ctx, q, args...)
	if err == nil && tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return err
}
