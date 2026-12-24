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
	// Незакрытые — первыми, внутри по последней активности: обращение, в которое только что
	// дописали, не должно утонуть под свежими, а неотвеченное — выпасть за край списка.
	q := `SELECT ` + supportCols + ` FROM support_tickets
		ORDER BY (status = 'closed'), updated_at DESC LIMIT $1 OFFSET $2`
	return r.list(ctx, q, limit, offset)
}

func (r *SupportRepo) Update(ctx context.Context, t *entity.SupportTicket) error {
	q := `UPDATE support_tickets SET status=$2, admin_reply=$3, updated_at=NOW() WHERE id=$1`
	_, err := r.db.Pool.Exec(ctx, q, t.ID, t.Status, t.AdminReply)
	return err
}

// AddMessage — сообщение в переписку. Ответ поддержки заодно кладётся в admin_reply:
// прежние сборки приложения читают только это поле и должны видеть свежий ответ.
func (r *SupportRepo) AddMessage(ctx context.Context, ticketID uuid.UUID, fromAdmin bool, body, status string) (*entity.SupportMessage, error) {
	tx, err := r.db.Pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	m := &entity.SupportMessage{ID: uuid.New(), TicketID: ticketID, FromAdmin: fromAdmin, Body: body}
	if err := tx.QueryRow(ctx, `
		INSERT INTO support_messages (id, ticket_id, from_admin, body) VALUES ($1, $2, $3, $4)
		RETURNING created_at`, m.ID, ticketID, fromAdmin, body).Scan(&m.CreatedAt); err != nil {
		return nil, fmt.Errorf("SupportRepo.AddMessage: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		UPDATE support_tickets
		SET status = COALESCE(NULLIF($2, ''), status),
		    admin_reply = CASE WHEN $3 THEN $4 ELSE admin_reply END,
		    updated_at = NOW()
		WHERE id = $1`, ticketID, status, fromAdmin, body); err != nil {
		return nil, fmt.Errorf("SupportRepo.AddMessage: %w", err)
	}
	return m, tx.Commit(ctx)
}

func (r *SupportRepo) SetStatus(ctx context.Context, ticketID uuid.UUID, status string) error {
	_, err := r.db.Pool.Exec(ctx, `UPDATE support_tickets SET status = $2, updated_at = NOW() WHERE id = $1`, ticketID, status)
	return err
}

func (r *SupportRepo) AttachMessages(ctx context.Context, tickets []*entity.SupportTicket) error {
	if len(tickets) == 0 {
		return nil
	}
	byID := make(map[uuid.UUID]*entity.SupportTicket, len(tickets))
	ids := make([]uuid.UUID, 0, len(tickets))
	for _, t := range tickets {
		t.Messages = nil
		byID[t.ID] = t
		ids = append(ids, t.ID)
	}
	rows, err := r.db.Pool.Query(ctx, `
		SELECT id, ticket_id, from_admin, body, created_at FROM support_messages
		WHERE ticket_id = ANY($1) ORDER BY created_at, id`, ids)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var m entity.SupportMessage
		if err := rows.Scan(&m.ID, &m.TicketID, &m.FromAdmin, &m.Body, &m.CreatedAt); err != nil {
			return err
		}
		if t := byID[m.TicketID]; t != nil {
			t.Messages = append(t.Messages, m)
		}
	}
	return rows.Err()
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
