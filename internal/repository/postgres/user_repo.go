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

type UserRepo struct {
	db *DB
}

func NewUserRepo(db *DB) *UserRepo {
	return &UserRepo{db: db}
}

func (r *UserRepo) Create(ctx context.Context, u *entity.User) error {
	q := `
		INSERT INTO users (id, phone, full_name, company_name, role, user_type, region, status, is_verified, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)
	`
	_, err := r.db.Pool.Exec(ctx, q,
		u.ID, u.Phone, u.FullName, u.CompanyName,
		u.Role, u.UserType, u.Region,
		u.Status, u.IsVerified,
		u.CreatedAt, u.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("UserRepo.Create: %w", err)
	}
	return nil
}

func (r *UserRepo) GetByID(ctx context.Context, id uuid.UUID) (*entity.User, error) {
	q := `
		SELECT id, phone, full_name, company_name, role, user_type, region, status, is_verified, created_at, updated_at
		FROM users WHERE id = $1
	`
	row := r.db.Pool.QueryRow(ctx, q, id)
	return scanUser(row)
}

func (r *UserRepo) GetByPhone(ctx context.Context, phone string) (*entity.User, error) {
	q := `
		SELECT id, phone, full_name, company_name, role, user_type, region, status, is_verified, created_at, updated_at
		FROM users WHERE phone = $1
	`
	row := r.db.Pool.QueryRow(ctx, q, phone)
	return scanUser(row)
}

func (r *UserRepo) Update(ctx context.Context, u *entity.User) error {
	q := `
		UPDATE users
		SET full_name=$2, company_name=$3, region=$4, status=$5, is_verified=$6,
		    fcm_token=$7, role=$8, user_type=$9, updated_at=NOW()
		WHERE id=$1
	`
	_, err := r.db.Pool.Exec(ctx, q,
		u.ID, u.FullName, u.CompanyName, u.Region, u.Status, u.IsVerified, u.FCMToken,
		u.Role, u.UserType,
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

	// count
	var total int64
	countQ := "SELECT COUNT(*) FROM users " + where
	if err := r.db.Pool.QueryRow(ctx, countQ, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("UserRepo.List count: %w", err)
	}

	// data
	args = append(args, f.Limit, f.Offset)
	dataQ := fmt.Sprintf(`
		SELECT id, phone, full_name, company_name, role, user_type, region, status, is_verified, created_at, updated_at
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

// scanUser работает и с pgx.Row и с pgx.Rows
func scanUser(row pgx.Row) (*entity.User, error) {
	var u entity.User
	err := row.Scan(
		&u.ID, &u.Phone, &u.FullName, &u.CompanyName,
		&u.Role, &u.UserType, &u.Region,
		&u.Status, &u.IsVerified,
		&u.CreatedAt, &u.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domainerrors.ErrNotFound
		}
		return nil, fmt.Errorf("scanUser: %w", err)
	}
	return &u, nil
}

func (r *UserRepo) GetByInviteCode(ctx context.Context, code string) (*entity.User, error) {
	const q = `SELECT id, phone, full_name, company_name, role, user_type, region,
		status, is_verified, created_at, updated_at
		FROM users WHERE UPPER(invite_code) = UPPER($1) LIMIT 1`
	row := r.db.Pool.QueryRow(ctx, q, code)
	return scanUser(row)
}