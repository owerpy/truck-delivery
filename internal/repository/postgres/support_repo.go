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

type SupportRepo struct{ db *DB }

func NewSupportRepo(db *DB) *SupportRepo { return &SupportRepo{db: db} }

const supportCols = `id, user_id, subject, message, status, admin_reply, created_at, updated_at`

func (r *SupportRepo) Create(ctx context.Context, t *entity.SupportTicket) error {
	q := `INSERT INTO support_tickets (id, user_id, subject, message, status, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7)`
	_, err := r.db.Pool.Exec(ctx, q,
		t.ID, t.UserID, t.Subject, t.Message, t.Status, t.CreatedAt, t.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("SupportRepo.Create: %w", err)
	}
	return nil
}

func (r *SupportRepo) GetByID(ctx context.Context, id uuid.UUID) (*entity.SupportTicket, error) {
	q := `SELECT ` + supportCols + ` FROM support_tickets WHERE id=$1`
	return scanTicket(r.db.Pool.QueryRow(ctx, q, id))
}

func (r *SupportRepo) ListByUser(ctx context.Context, userID uuid.UUID) ([]*entity.SupportTicket, error) {
	q := `SELECT ` + supportCols + ` FROM support_tickets WHERE user_id=$1 ORDER BY created_at DESC`
	return r.list(ctx, q, userID)
}

func (r *SupportRepo) ListAll(ctx context.Context, limit, offset int) ([]*entity.SupportTicket, error) {
	q := `SELECT ` + supportCols + ` FROM support_tickets ORDER BY created_at DESC LIMIT $1 OFFSET $2`
	return r.list(ctx, q, limit, offset)
}

func (r *SupportRepo) Update(ctx context.Context, t *entity.SupportTicket) error {
	q := `UPDATE support_tickets SET status=$2, admin_reply=$3, updated_at=NOW() WHERE id=$1`
	_, err := r.db.Pool.Exec(ctx, q, t.ID, t.Status, t.AdminReply)
	return err
}

func (r *SupportRepo) list(ctx context.Context, q string, args ...any) ([]*entity.SupportTicket, error) {
	rows, err := r.db.Pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []*entity.SupportTicket
	for rows.Next() {
		t, err := scanTicket(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, t)
	}
	return list, nil
}

func scanTicket(row pgx.Row) (*entity.SupportTicket, error) {
	var t entity.SupportTicket
	err := row.Scan(
		&t.ID, &t.UserID, &t.Subject, &t.Message, &t.Status, &t.AdminReply,
		&t.CreatedAt, &t.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domainerrors.ErrNotFound
		}
		return nil, fmt.Errorf("scanTicket: %w", err)
	}
	return &t, nil
}
