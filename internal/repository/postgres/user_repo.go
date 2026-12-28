package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/truck-delivery/platform/internal/domain/entity"
	domainerrors "github.com/truck-delivery/platform/internal/domain/errors"
	"github.com/truck-delivery/platform/internal/domain/repository"
)

type UserRepo struct {
	db *DB
}

func NewUserRepo(db *DB) *UserRepo {
	return &UserRepo{db: db}
}

const userColumns = `id, phone, full_name, company_name, role, user_type, region,
	status, is_verified, COALESCE(invite_code,''), fcm_token, created_at, updated_at,
	last_seen_at, COALESCE(last_seen_source,'')`

func (r *UserRepo) Create(ctx context.Context, u *entity.User) error {
	var inviteCode interface{} = u.InviteCode
	if u.InviteCode == "" {
		inviteCode = nil
	}
	q := `
		INSERT INTO users (id, phone, full_name, company_name, role, user_type, region,
			status, is_verified, invite_code, fcm_token, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)
	`
	_, err := r.db.Pool.Exec(ctx, q,
		u.ID, u.Phone, u.FullName, u.CompanyName,
		u.Role, u.UserType, u.Region,
		u.Status, u.IsVerified, inviteCode, u.FCMToken,
		u.CreatedAt, u.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("UserRepo.Create: %w", err)
	}
	return nil
}

func (r *UserRepo) GetByID(ctx context.Context, id uuid.UUID) (*entity.User, error) {
	q := `SELECT ` + userColumns + ` FROM users WHERE id = $1 AND deleted_at IS NULL`
	return scanUser(r.db.Pool.QueryRow(ctx, q, id))
}

func (r *UserRepo) GetByPhone(ctx context.Context, phone string) (*entity.User, error) {
	q := `SELECT ` + userColumns + ` FROM users WHERE phone = $1 AND deleted_at IS NULL`
	return scanUser(r.db.Pool.QueryRow(ctx, q, phone))
}

// GetByPhoneAndRole — аккаунт по паре (телефон, роль). Один номер может иметь
// несколько аккаунтов с разными ролями (заказчик / водитель / владелец).
func (r *UserRepo) GetByPhoneAndRole(ctx context.Context, phone string, role entity.Role) (*entity.User, error) {
	q := `SELECT ` + userColumns + ` FROM users WHERE phone = $1 AND role = $2 AND deleted_at IS NULL`
	return scanUser(r.db.Pool.QueryRow(ctx, q, phone, string(role)))
}

// GetByIDs — пользователи по списку id ОДНИМ запросом (карта id→User).
func (r *UserRepo) GetByIDs(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]*entity.User, error) {
	out := make(map[uuid.UUID]*entity.User)
	if len(ids) == 0 {
		return out, nil
	}
	q := `SELECT ` + userColumns + ` FROM users WHERE id = ANY($1)`
	rows, err := r.db.Pool.Query(ctx, q, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		out[u.ID] = u
	}
	return out, rows.Err()
}

func (r *UserRepo) Update(ctx context.Context, u *entity.User) error {
	var inviteCode interface{} = u.InviteCode
	if u.InviteCode == "" {
		inviteCode = nil
	}
	q := `
		UPDATE users
		SET full_name=$2, company_name=$3, region=$4, status=$5, is_verified=$6,
		    fcm_token=$7, role=$8, user_type=$9, invite_code=$10, phone=$11, updated_at=NOW()
		WHERE id=$1
	`
	_, err := r.db.Pool.Exec(ctx, q,
		u.ID, u.FullName, u.CompanyName, u.Region, u.Status, u.IsVerified, u.FCMToken,
		u.Role, u.UserType, inviteCode, u.Phone,
	)
	if err != nil {
		return fmt.Errorf("UserRepo.Update: %w", err)
	}
	return nil
}

func (r *UserRepo) List(ctx context.Context, f repository.UserFilter) ([]*entity.User, int64, error) {
	args := []any{}
	// удалённых в списках админки не показываем
	where := "WHERE deleted_at IS NULL"
	i := 1

	if f.Role != nil {
		where += fmt.Sprintf(" AND role=$%d", i)
		args = append(args, *f.Role)
		i++
	}
	if f.Status != nil {
		where += fmt.Sprintf(" AND status=$%d", i)
		args = append(args, *f.Status)
		i++
	}

	var total int64
	countQ := "SELECT COUNT(*) FROM users " + where
	if err := r.db.Pool.QueryRow(ctx, countQ, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("UserRepo.List count: %w", err)
	}

	args = append(args, f.Limit, f.Offset)
	dataQ := fmt.Sprintf(`SELECT `+userColumns+`
		FROM users %s
		ORDER BY created_at DESC
		LIMIT $%d OFFSET $%d
	`, where, i, i+1)

	rows, err := r.db.Pool.Query(ctx, dataQ, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("UserRepo.List query: %w", err)
	}
	defer rows.Close()

	var users []*entity.User
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, 0, err
		}
		users = append(users, u)
	}
	return users, total, nil
}

func (r *UserRepo) GetByInviteCode(ctx context.Context, code string) (*entity.User, error) {
	q := `SELECT ` + userColumns + ` FROM users WHERE UPPER(invite_code) = UPPER($1)
		 AND deleted_at IS NULL LIMIT 1`
	return scanUser(r.db.Pool.QueryRow(ctx, q, code))
}

// scanUser работает и с pgx.Row, и с pgx.Rows
func scanUser(row pgx.Row) (*entity.User, error) {
	var u entity.User
	err := row.Scan(
		&u.ID, &u.Phone, &u.FullName, &u.CompanyName,
		&u.Role, &u.UserType, &u.Region,
		&u.Status, &u.IsVerified, &u.InviteCode, &u.FCMToken,
		&u.CreatedAt, &u.UpdatedAt, &u.LastSeenAt, &u.LastSeenSource,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domainerrors.ErrNotFound
		}
		return nil, fmt.Errorf("scanUser: %w", err)
	}
	return &u, nil
}

// TouchLastSeen — отметить, что пользователь только что пользовался приложением.
// Вызывается из middleware с ограничением частоты, поэтому запрос лёгкий.
func (r *UserRepo) TouchLastSeen(ctx context.Context, id uuid.UUID, v entity.Visit) error {
	_, err := r.db.Pool.Exec(ctx,
		`UPDATE users SET last_seen_at = NOW(),
		 last_seen_source = COALESCE(NULLIF($2,''), last_seen_source),
		 app_platform   = CASE WHEN $5 > 0 THEN $3 ELSE app_platform END,
		 app_version    = CASE WHEN $5 > 0 THEN $4 ELSE app_version END,
		 app_version_at = CASE WHEN $5 > 0 THEN NOW() ELSE app_version_at END,
		 app_build      = CASE WHEN $5 > 0 THEN $5 ELSE app_build END
		 WHERE id = $1`, id, v.Source, v.Platform, v.Version, v.Build)
	if err != nil {
		return err
	}
	// История заходов по дням — для DAU/WAU/MAU в аналитике.
	_, err = r.db.Pool.Exec(ctx,
		`INSERT INTO user_activity_days (user_id, day, source)
		 VALUES ($1, (NOW() AT TIME ZONE 'Asia/Tashkent')::date, $2)
		 ON CONFLICT (user_id, day) DO NOTHING`, id, v.Source)
	return err
}

// DeleteAccount — удаление аккаунта по требованию пользователя.
//
// Строку users физически не удаляем: на неё без ON DELETE ссылаются
// orders.customer_id и ratings.customer_id, и удаление оборвало бы историю
// сделок у второй стороны. Вместо этого стираем всё персональное, а аккаунт
// помечаем удалённым — войти по нему больше нельзя.
//
// Телефон заменяем заглушкой, чтобы человек мог зарегистрироваться заново
// на тот же номер: уникальность в базе стоит на паре (телефон, роль).
func (r *UserRepo) DeleteAccount(ctx context.Context, id uuid.UUID) error {
	tx, err := r.db.Pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("DeleteAccount begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// Телефон нужен, чтобы убрать привязку Telegram по номеру.
	var phone string
	var deleted *time.Time
	err = tx.QueryRow(ctx,
		`SELECT phone, deleted_at FROM users WHERE id = $1`, id).Scan(&phone, &deleted)
	if errors.Is(err, pgx.ErrNoRows) {
		return domainerrors.ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("DeleteAccount load: %w", err)
	}
	if deleted != nil {
		return nil // уже удалён — повторный запрос считаем успешным
	}

	// Данные водителя: права, документы и история перемещений — всё личное.
	// Каскады по driver_profiles не сработают (профиль мы оставляем), поэтому
	// чистим явно.
	stmts := []struct {
		q    string
		args []any
	}{
		{`DELETE FROM driver_documents WHERE driver_id IN
		    (SELECT id FROM driver_profiles WHERE user_id = $1)`, []any{id}},
		{`DELETE FROM geo_snapshots WHERE driver_id IN
		    (SELECT id FROM driver_profiles WHERE user_id = $1)`, []any{id}},
		{`DELETE FROM vehicles WHERE driver_id IN
		    (SELECT id FROM driver_profiles WHERE user_id = $1)`, []any{id}},
		{`UPDATE driver_profiles SET license_no = '', status = 'offline',
		    fleet_id = NULL, updated_at = NOW() WHERE user_id = $1`, []any{id}},
		{`DELETE FROM telegram_contacts WHERE phone = $1`, []any{phone}},
		{`DELETE FROM support_tickets WHERE user_id = $1`, []any{id}},
		{`DELETE FROM call_taps WHERE caller_id = $1 OR target_user_id = $1`, []any{id}},
	}
	for _, s := range stmts {
		if _, e := tx.Exec(ctx, s.q, s.args...); e != nil {
			return fmt.Errorf("DeleteAccount cleanup: %w", e)
		}
	}

	// Заглушка влезает в VARCHAR(20): 'del_' + 12 знаков.
	stub := "del_" + strings.ReplaceAll(id.String(), "-", "")[:12]
	_, err = tx.Exec(ctx, `
		UPDATE users SET
			phone        = $2,
			full_name    = 'Удалённый пользователь',
			company_name = NULL,
			region       = '',
			status       = 'blocked',
			is_verified  = FALSE,
			invite_code  = NULL,
			fcm_token    = '',
			telegram_id  = NULL,
			deleted_at   = NOW(),
			updated_at   = NOW()
		WHERE id = $1`, id, stub)
	if err != nil {
		return fmt.Errorf("DeleteAccount wipe: %w", err)
	}
	return tx.Commit(ctx)
}

// CreateDeletionRequest — заявка на удаление с сайта, от человека, у которого
// приложение уже удалено. Обрабатывается вручную через админку.
func (r *UserRepo) CreateDeletionRequest(ctx context.Context, phone, note string) error {
	_, err := r.db.Pool.Exec(ctx,
		`INSERT INTO account_deletion_requests (phone, note) VALUES ($1, $2)`,
		phone, note)
	if err != nil {
		return fmt.Errorf("CreateDeletionRequest: %w", err)
	}
	return nil
}

// ListDeletionRequests отдаёт заявки, новые сверху, и сразу подтягивает
// аккаунты с тем же номером — иначе админу пришлось бы искать их руками.
func (r *UserRepo) ListDeletionRequests(ctx context.Context, status string, limit int) ([]*entity.DeletionRequest, error) {
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	q := `SELECT id, phone, note, status, created_at, processed_at
	        FROM account_deletion_requests`
	args := []any{}
	if status != "" {
		q += ` WHERE status = $1`
		args = append(args, status)
	}
	q += fmt.Sprintf(` ORDER BY created_at DESC LIMIT %d`, limit)

	rows, err := r.db.Pool.Query(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("ListDeletionRequests: %w", err)
	}
	defer rows.Close()

	var out []*entity.DeletionRequest
	phones := map[string][]*entity.DeletionRequest{}
	for rows.Next() {
		d := &entity.DeletionRequest{}
		if err := rows.Scan(&d.ID, &d.Phone, &d.Note, &d.Status, &d.CreatedAt, &d.ProcessedAt); err != nil {
			return nil, err
		}
		out = append(out, d)
		phones[d.Phone] = append(phones[d.Phone], d)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return out, nil
	}

	// Номера ищем одним запросом на всю страницу.
	list := make([]string, 0, len(phones))
	for p := range phones {
		list = append(list, p)
	}
	mrows, err := r.db.Pool.Query(ctx,
		`SELECT id, phone, role, full_name FROM users
		  WHERE phone = ANY($1) AND deleted_at IS NULL`, list)
	if err != nil {
		return out, nil // заявки важнее совпадений: отдаём что есть
	}
	defer mrows.Close()
	for mrows.Next() {
		var id uuid.UUID
		var phone, role, name string
		if err := mrows.Scan(&id, &phone, &role, &name); err != nil {
			break
		}
		for _, d := range phones[phone] {
			d.Matches = append(d.Matches, entity.DeletionMatch{UserID: id, Role: role, FullName: name})
		}
	}
	return out, nil
}

// SetDeletionRequestStatus отмечает заявку обработанной или отклонённой.
func (r *UserRepo) SetDeletionRequestStatus(ctx context.Context, id uuid.UUID, status string) error {
	_, err := r.db.Pool.Exec(ctx,
		`UPDATE account_deletion_requests
		    SET status = $2, processed_at = NOW()
		  WHERE id = $1`, id, status)
	if err != nil {
		return fmt.Errorf("SetDeletionRequestStatus: %w", err)
	}
	return nil
}

// CountNewDeletionRequests — счётчик для бейджа в меню панели.
func (r *UserRepo) CountNewDeletionRequests(ctx context.Context) (int, error) {
	var n int
	err := r.db.Pool.QueryRow(ctx,
		`SELECT COUNT(*) FROM account_deletion_requests WHERE status = 'new'`).Scan(&n)
	return n, err
}
