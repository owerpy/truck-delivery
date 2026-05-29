package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	domainerrors "github.com/truck-delivery/platform/internal/domain/errors"
	"github.com/truck-delivery/platform/internal/domain/entity"
	"github.com/truck-delivery/platform/internal/domain/repository"
)

type OrderRepo struct {
	db *DB
}

func NewOrderRepo(db *DB) *OrderRepo {
	return &OrderRepo{db: db}
}

func (r *OrderRepo) Create(ctx context.Context, o *entity.Order) error {
	q := `
		INSERT INTO orders (
			id, customer_id, load_address, unload_address,
			cargo_description, weight_kg, volume_m3,
			vehicle_type_req, delivery_type, scheduled_at,
			status, created_at, updated_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)
	`
	_, err := r.db.Pool.Exec(ctx, q,
		o.ID, o.CustomerID, o.LoadAddress, o.UnloadAddress,
		o.CargoDescription, o.WeightKg, o.VolumeM3,
		o.VehicleTypeReq, o.DeliveryType, o.ScheduledAt,
		o.Status, o.CreatedAt, o.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("OrderRepo.Create: %w", err)
	}
	return nil
}

func (r *OrderRepo) GetByID(ctx context.Context, id uuid.UUID) (*entity.Order, error) {
	q := `
		SELECT id, customer_id, assigned_driver_id,
		       load_address, unload_address, cargo_description,
		       weight_kg, volume_m3, vehicle_type_req,
		       delivery_type, scheduled_at, status, total_cost,
		       created_at, updated_at
		FROM orders WHERE id = $1
	`
	row := r.db.Pool.QueryRow(ctx, q, id)
	return scanOrder(row)
}

func (r *OrderRepo) Update(ctx context.Context, o *entity.Order) error {
	q := `
		UPDATE orders
		SET assigned_driver_id=$2, status=$3, total_cost=$4, updated_at=NOW()
		WHERE id=$1
	`
	_, err := r.db.Pool.Exec(ctx, q, o.ID, o.AssignedDriverID, o.Status, o.TotalCost)
	if err != nil {
		return fmt.Errorf("OrderRepo.Update: %w", err)
	}
	return nil
}

func (r *OrderRepo) LogStatusChange(ctx context.Context, orderID uuid.UUID, from, to entity.OrderStatus) error {
	q := `INSERT INTO order_status_log (order_id, from_status, to_status) VALUES ($1,$2,$3)`
	var fromVal interface{}
	if from == "" {
		fromVal = nil
	} else {
		fromVal = from
	}
	_, err := r.db.Pool.Exec(ctx, q, orderID, fromVal, to)
	return err
}

func (r *OrderRepo) List(ctx context.Context, f repository.OrderFilter) ([]*entity.Order, int64, error) {
	args := []any{}
	where := "WHERE 1=1"
	i := 1

	if f.CustomerID != nil {
		where += fmt.Sprintf(" AND customer_id=$%d", i)
		args = append(args, *f.CustomerID)
		i++
	}
	if f.DriverID != nil {
		where += fmt.Sprintf(" AND assigned_driver_id=$%d", i)
		args = append(args, *f.DriverID)
		i++
	}
	if f.Status != nil {
		where += fmt.Sprintf(" AND status=$%d", i)
		args = append(args, *f.Status)
		i++
	}
	if f.Type != nil {
		where += fmt.Sprintf(" AND delivery_type=$%d", i)
		args = append(args, *f.Type)
		i++
	}

	var total int64
	if err := r.db.Pool.QueryRow(ctx, "SELECT COUNT(*) FROM orders "+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	args = append(args, f.Limit, f.Offset)
	dataQ := fmt.Sprintf(`
		SELECT id, customer_id, assigned_driver_id,
		       load_address, unload_address, cargo_description,
		       weight_kg, volume_m3, vehicle_type_req,
		       delivery_type, scheduled_at, status, total_cost,
		       created_at, updated_at
		FROM orders %s
		ORDER BY created_at DESC
		LIMIT $%d OFFSET $%d
	`, where, i, i+1)

	rows, err := r.db.Pool.Query(ctx, dataQ, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var orders []*entity.Order
	for rows.Next() {
		o, err := scanOrder(rows)
		if err != nil {
			return nil, 0, err
		}
		orders = append(orders, o)
	}
	return orders, total, nil
}

func scanOrder(row pgx.Row) (*entity.Order, error) {
	var o entity.Order
	err := row.Scan(
		&o.ID, &o.CustomerID, &o.AssignedDriverID,
		&o.LoadAddress, &o.UnloadAddress, &o.CargoDescription,
		&o.WeightKg, &o.VolumeM3, &o.VehicleTypeReq,
		&o.DeliveryType, &o.ScheduledAt, &o.Status, &o.TotalCost,
		&o.CreatedAt, &o.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domainerrors.ErrNotFound
		}
		return nil, fmt.Errorf("scanOrder: %w", err)
	}
	return &o, nil
}
