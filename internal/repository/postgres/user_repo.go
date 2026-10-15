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
	q := `SELECT ` + userColumns + ` FROM users WHERE id = $1`
	return scanUser(r.db.Pool.QueryRow(ctx, q, id))
}

func (r *UserRepo) GetByPhone(ctx context.Context, phone string) (*entity.User, error) {
	q := `SELECT ` + userColumns + ` FROM users WHERE phone = $1`
	return scanUser(r.db.Pool.QueryRow(ctx, q, phone))
}

// GetByPhoneAndRole — аккаунт по паре (телефон, роль). Один номер может иметь
// несколько аккаунтов с разными ролями (заказчик / водитель / владелец).
func (r *UserRepo) GetByPhoneAndRole(ctx context.Context, phone string, role entity.Role) (*entity.User, error) {
	q := `SELECT ` + userColumns + ` FROM users WHERE phone = $1 AND role = $2`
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
	where := "WHERE 1=1"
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
	q := `SELECT ` + userColumns + ` FROM users WHERE UPPER(invite_code) = UPPER($1) LIMIT 1`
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
func (r *UserRepo) TouchLastSeen(ctx context.Context, id uuid.UUID, source string) error {
	_, err := r.db.Pool.Exec(ctx,
		`UPDATE users SET last_seen_at = NOW(),
		 last_seen_source = COALESCE(NULLIF($2,''), last_seen_source)
		 WHERE id = $1`, id, source)
	return err
}
