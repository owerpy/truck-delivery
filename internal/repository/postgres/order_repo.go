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
	created_at, updated_at,
	confirm_state, offered_price, reserved_until,
	(status IN ('created', 'searching') AND COALESCE(still_asked_at > updated_at AND still_asked_at > NOW() - INTERVAL '3 days', FALSE)) AS ask_still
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
	for _, w := range o.Waypoints {
		wid := w.ID
		if wid == uuid.Nil {
			wid = uuid.New()
		}
		if _, werr := r.db.Pool.Exec(ctx,
			`INSERT INTO order_waypoints (id, order_id, seq, country, region, comment)
			 VALUES ($1,$2,$3,$4,$5,$6)`,
			wid, o.ID, w.Seq, w.Country, w.Region, w.Comment); werr != nil {
			return fmt.Errorf("OrderRepo.Create waypoint: %w", werr)
		}
	}
	return nil
}

// loadWaypoints батчем загружает точки маршрута для набора заявок.
func (r *OrderRepo) loadWaypoints(ctx context.Context, orderIDs []uuid.UUID) (map[uuid.UUID][]entity.OrderWaypoint, error) {
	out := make(map[uuid.UUID][]entity.OrderWaypoint)
	if len(orderIDs) == 0 {
		return out, nil
	}
	rows, err := r.db.Pool.Query(ctx,
		`SELECT id, order_id, seq, country, region, comment
		 FROM order_waypoints WHERE order_id = ANY($1) ORDER BY order_id, seq`,
		orderIDs)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var w entity.OrderWaypoint
		if err := rows.Scan(&w.ID, &w.OrderID, &w.Seq, &w.Country, &w.Region, &w.Comment); err != nil {
			return out, err
		}
		out[w.OrderID] = append(out[w.OrderID], w)
	}
	return out, nil
}

func (r *OrderRepo) GetByID(ctx context.Context, id uuid.UUID) (*entity.Order, error) {
	q := `SELECT ` + orderColumns + ` FROM orders WHERE id = $1`
	row := r.db.Pool.QueryRow(ctx, q, id)
	o, err := scanOrder(row)
	if err != nil {
		return nil, err
	}
	if wps, werr := r.loadWaypoints(ctx, []uuid.UUID{o.ID}); werr == nil {
		o.Waypoints = wps[o.ID]
	}
	return o, nil
}

func (r *OrderRepo) Update(ctx context.Context, o *entity.Order) error {
	q := `
		UPDATE orders
		SET assigned_driver_id=$2, status=$3, total_cost=$4,
		    waiting_started_at=$5, waiting_minutes=$6, waiting_surcharge_uzs=$7,
		    confirm_state=$8, offered_price=$9, reserved_until=$10,
		    updated_at=NOW()
		WHERE id=$1
	`
	cs := o.ConfirmState
	if cs == "" {
		cs = entity.ConfirmConfirmed
	}
	_, err := r.db.Pool.Exec(ctx, q,
		o.ID, o.AssignedDriverID, o.Status, o.TotalCost,
		o.WaitingStartedAt, o.WaitingMinutes, o.WaitingSurchargeUzs,
		cs, o.OfferedPrice, o.ReservedUntil,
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
	ids := make([]uuid.UUID, 0, len(orders))
	for _, o := range orders {
		ids = append(ids, o.ID)
	}
	if wps, werr := r.loadWaypoints(ctx, ids); werr == nil {
		for _, o := range orders {
			o.Waypoints = wps[o.ID]
		}
	}
	return orders, total, nil
}

// ActiveByDriverIDs — активные заявки (in_progress / driver_picked) для списка
// водителей ОДНИМ запросом. Возвращает map[driverID]*Order, где для каждого
// водителя берётся приоритетная заявка (in_progress важнее driver_picked).
// Это убирает N+1: вместо запроса на каждого водителя — один на весь автопарк.
// ActiveOrdersByDriverID — ВСЕ активные заявки одного водителя (для догруза:
// новую заявку сверяем с каждой уже активной).
func (r *OrderRepo) ActiveOrdersByDriverID(ctx context.Context, driverID uuid.UUID) ([]*entity.Order, error) {
	q := `SELECT ` + orderColumns + `
		FROM orders
		WHERE assigned_driver_id = $1
		  AND status IN ('in_progress','driver_picked','to_pickup','arrived_pickup','loading')
		ORDER BY created_at DESC`
	rows, err := r.db.Pool.Query(ctx, q, driverID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var orders []*entity.Order
	for rows.Next() {
		o, err := scanOrder(rows)
		if err != nil {
			return nil, err
		}
		orders = append(orders, o)
	}
	if rerr := rows.Err(); rerr != nil {
		return nil, rerr
	}

	ids := make([]uuid.UUID, 0, len(orders))
	for _, o := range orders {
		ids = append(ids, o.ID)
	}
	if wps, werr := r.loadWaypoints(ctx, ids); werr == nil {
		for _, o := range orders {
			o.Waypoints = wps[o.ID]
		}
	}
	return orders, nil
}

func (r *OrderRepo) ActiveByDriverIDs(ctx context.Context, driverIDs []uuid.UUID) (map[uuid.UUID]*entity.Order, error) {
	result := make(map[uuid.UUID]*entity.Order)
	if len(driverIDs) == 0 {
		return result, nil
	}
	q := `SELECT ` + orderColumns + `
		FROM orders
		WHERE assigned_driver_id = ANY($1)
		  AND status IN ('in_progress','driver_picked','to_pickup','arrived_pickup','loading')
		ORDER BY (status='in_progress') DESC, created_at DESC`
	rows, err := r.db.Pool.Query(ctx, q, driverIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var orders []*entity.Order
	for rows.Next() {
		o, err := scanOrder(rows)
		if err != nil {
			return nil, err
		}
		orders = append(orders, o)
	}
	if rerr := rows.Err(); rerr != nil {
		return nil, rerr
	}

	ids := make([]uuid.UUID, 0, len(orders))
	for _, o := range orders {
		ids = append(ids, o.ID)
	}
	if wps, werr := r.loadWaypoints(ctx, ids); werr == nil {
		for _, o := range orders {
			o.Waypoints = wps[o.ID]
		}
	}

	// ORDER BY уже отсортировал приоритетные первыми — берём первую на водителя.
	for _, o := range orders {
		if o.AssignedDriverID == nil {
			continue
		}
		did := *o.AssignedDriverID
		if _, exists := result[did]; !exists {
			result[did] = o
		}
	}
	return result, nil
}

// CompletedCountByDriverIDsInMonth — кол-во завершённых заявок за месяц ref
// для списка водителей ОДНИМ запросом (для дашборда автопарка).
func (r *OrderRepo) CompletedCountByDriverIDsInMonth(ctx context.Context, driverIDs []uuid.UUID, ref time.Time) (int, error) {
	if len(driverIDs) == 0 {
		return 0, nil
	}
	q := `SELECT COUNT(*) FROM orders
		WHERE assigned_driver_id = ANY($1)
		  AND status='completed'
		  AND date_trunc('month', created_at) = date_trunc('month', $2::timestamptz)`
	var n int
	if err := r.db.Pool.QueryRow(ctx, q, driverIDs, ref).Scan(&n); err != nil {
		return 0, err
	}
	return n, nil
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
		&o.ConfirmState, &o.OfferedPrice, &o.ReservedUntil,
		&o.AskStill,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domainerrors.ErrNotFound
		}
		return nil, fmt.Errorf("scanOrder: %w", err)
	}
	return &o, nil
}

// ReserveDriver атомарно бронирует заявку за водителем: только если она ещё в
// поиске (двое нажали «Взять» одновременно — бронь получит один).
func (r *OrderRepo) ReserveDriver(ctx context.Context, orderID, driverID uuid.UUID, offered *float64, until time.Time) (bool, error) {
	tag, err := r.db.Pool.Exec(ctx, `UPDATE orders
		SET assigned_driver_id=$2, status='driver_picked', confirm_state='pending',
		    offered_price=$3, reserved_until=$4, updated_at=NOW()
		WHERE id=$1 AND status='searching'`, orderID, driverID, offered, until)
	if err != nil {
		return false, fmt.Errorf("OrderRepo.ReserveDriver: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

func (r *OrderRepo) MarkDeclined(ctx context.Context, orderID, driverID uuid.UUID) error {
	_, err := r.db.Pool.Exec(ctx, `INSERT INTO order_declined_drivers (order_id, driver_id) VALUES ($1,$2)
		ON CONFLICT DO NOTHING`, orderID, driverID)
	return err
}

func (r *OrderRepo) IsDeclined(ctx context.Context, orderID, driverID uuid.UUID) (bool, error) {
	var ok bool
	err := r.db.Pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM order_declined_drivers WHERE order_id=$1 AND driver_id=$2)`,
		orderID, driverID).Scan(&ok)
	return ok, err
}

// ExpiredReservations — брони, на которые заказчик не ответил вовремя.
func (r *OrderRepo) ExpiredReservations(ctx context.Context, now time.Time) ([]*entity.Order, error) {
	rows, err := r.db.Pool.Query(ctx, `SELECT `+orderColumns+` FROM orders
		WHERE confirm_state='pending' AND reserved_until IS NOT NULL AND reserved_until <= $1
		ORDER BY reserved_until LIMIT 200`, now)
	if err != nil {
		return nil, fmt.Errorf("OrderRepo.ExpiredReservations: %w", err)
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

// GetActiveIDByDriver — id активной заявки водителя (для привязки точек из Telegram).
func (r *OrderRepo) GetActiveIDByDriver(ctx context.Context, driverProfileID uuid.UUID) (*uuid.UUID, error) {
	var id uuid.UUID
	err := r.db.Pool.QueryRow(ctx, `
		SELECT id FROM orders
		WHERE assigned_driver_id = $1
		  AND status IN ('in_progress','driver_picked','to_pickup','arrived_pickup','loading')
		ORDER BY created_at DESC LIMIT 1`, driverProfileID).Scan(&id)
	if err != nil {
		return nil, err
	}
	return &id, nil
}
