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

type OrderRepo struct {
	db *DB
}

func NewOrderRepo(db *DB) *OrderRepo {
	return &OrderRepo{db: db}
}

const orderColumns = `
	id, COALESCE(order_number,'') AS order_number, customer_id, assigned_driver_id,
	from_country, from_region, to_country, to_region,
	load_address, unload_address, cargo_description,
	weight_kg, volume_m3, vehicle_type_req,
	delivery_type, scheduled_at, status, total_cost,
	waiting_started_at, waiting_minutes, waiting_surcharge_uzs,
	created_at, updated_at
`

func (r *OrderRepo) Create(ctx context.Context, o *entity.Order) error {
	q := `
		INSERT INTO orders (
			id, order_number, customer_id, load_address, unload_address,
			from_country, from_region, to_country, to_region,
			cargo_description, weight_kg, volume_m3,
			vehicle_type_req, delivery_type, scheduled_at,
			status, created_at, updated_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18)
	`
	_, err := r.db.Pool.Exec(ctx, q,
		o.ID, o.OrderNumber, o.CustomerID, o.LoadAddress, o.UnloadAddress,
		o.FromCountry, o.FromRegion, o.ToCountry, o.ToRegion,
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
	q := `SELECT ` + orderColumns + ` FROM orders WHERE id = $1`
	row := r.db.Pool.QueryRow(ctx, q, id)
	return scanOrder(row)
}

func (r *OrderRepo) Update(ctx context.Context, o *entity.Order) error {
	q := `
		UPDATE orders
		SET assigned_driver_id=$2, status=$3, total_cost=$4,
		    waiting_started_at=$5, waiting_minutes=$6, waiting_surcharge_uzs=$7,
		    updated_at=NOW()
		WHERE id=$1
	`
	_, err := r.db.Pool.Exec(ctx, q,
		o.ID, o.AssignedDriverID, o.Status, o.TotalCost,
		o.WaitingStartedAt, o.WaitingMinutes, o.WaitingSurchargeUzs,
	)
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

func (r *OrderRepo) CountToday(ctx context.Context) (int64, error) {
	var n int64
	err := r.db.Pool.QueryRow(ctx,
		`SELECT COUNT(*) FROM orders WHERE created_at::date = CURRENT_DATE`,
	).Scan(&n)
	return n, err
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
	if f.FromCountry != nil && *f.FromCountry != "" {
		where += fmt.Sprintf(" AND from_country=$%d", i)
		args = append(args, *f.FromCountry)
		i++
	}
	if f.FromRegion != nil && *f.FromRegion != "" {
		where += fmt.Sprintf(" AND from_region=$%d", i)
		args = append(args, *f.FromRegion)
		i++
	}
	if f.ToCountry != nil && *f.ToCountry != "" {
		where += fmt.Sprintf(" AND to_country=$%d", i)
		args = append(args, *f.ToCountry)
		i++
	}
	if f.ToRegion != nil && *f.ToRegion != "" {
		where += fmt.Sprintf(" AND to_region=$%d", i)
		args = append(args, *f.ToRegion)
		i++
	}
	if f.VehicleType != nil {
		where += fmt.Sprintf(" AND vehicle_type_req=$%d", i)
		args = append(args, *f.VehicleType)
		i++
	}
	if f.ScheduledDate != nil {
		where += fmt.Sprintf(" AND scheduled_at::date = $%d::date", i)
		args = append(args, *f.ScheduledDate)
		i++
	}

	var total int64
	if err := r.db.Pool.QueryRow(ctx, "SELECT COUNT(*) FROM orders "+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	args = append(args, f.Limit, f.Offset)
	dataQ := fmt.Sprintf(`SELECT `+orderColumns+`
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
		&o.ID, &o.OrderNumber, &o.CustomerID, &o.AssignedDriverID,
		&o.FromCountry, &o.FromRegion, &o.ToCountry, &o.ToRegion,
		&o.LoadAddress, &o.UnloadAddress, &o.CargoDescription,
		&o.WeightKg, &o.VolumeM3, &o.VehicleTypeReq,
		&o.DeliveryType, &o.ScheduledAt, &o.Status, &o.TotalCost,
		&o.WaitingStartedAt, &o.WaitingMinutes, &o.WaitingSurchargeUzs,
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
