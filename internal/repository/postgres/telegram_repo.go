package postgres

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/truck-delivery/platform/internal/domain/entity"
)

// TelegramRepo — контакты из бота и привязка telegram_id к аккаунтам.
type TelegramRepo struct{ db *DB }

func NewTelegramRepo(db *DB) *TelegramRepo { return &TelegramRepo{db: db} }

func (r *TelegramRepo) UpsertContact(ctx context.Context, telegramID int64, phone string) error {
	_, err := r.db.Pool.Exec(ctx, `
		INSERT INTO telegram_contacts (telegram_id, phone, updated_at)
		VALUES ($1, $2, NOW())
		ON CONFLICT (telegram_id) DO UPDATE SET phone = EXCLUDED.phone, updated_at = NOW()`,
		telegramID, phone)
	return err
}

func (r *TelegramRepo) GetPhoneByTelegramID(ctx context.Context, telegramID int64) (string, error) {
	var phone string
	err := r.db.Pool.QueryRow(ctx,
		`SELECT phone FROM telegram_contacts WHERE telegram_id = $1`, telegramID).Scan(&phone)
	return phone, err
}

func (r *TelegramRepo) SetUserTelegramID(ctx context.Context, userID uuid.UUID, telegramID int64) error {
	_, err := r.db.Pool.Exec(ctx,
		`UPDATE users SET telegram_id = $2, updated_at = NOW() WHERE id = $1`, userID, telegramID)
	return err
}

func (r *TelegramRepo) GetUserByTelegramAndRole(ctx context.Context, telegramID int64, role entity.Role) (*entity.User, error) {
	row := r.db.Pool.QueryRow(ctx,
		`SELECT `+userColumns+` FROM users WHERE telegram_id = $1 AND role = $2`, telegramID, role)
	return scanUser(row)
}

func (r *TelegramRepo) GetTelegramIDByUserID(ctx context.Context, userID uuid.UUID) (int64, bool) {
	var tg *int64
	if err := r.db.Pool.QueryRow(ctx,
		`SELECT telegram_id FROM users WHERE id = $1`, userID).Scan(&tg); err != nil || tg == nil {
		return 0, false
	}
	return *tg, true
}

// HasContactByPhone — телефон подтверждён через Telegram (пользователь делился контактом с ботом).
func (r *TelegramRepo) HasContactByPhone(ctx context.Context, phone string) bool {
	var exists bool
	err := r.db.Pool.QueryRow(ctx,
		`SELECT EXISTS(SELECT 1 FROM telegram_contacts WHERE phone = $1)`, phone).Scan(&exists)
	return err == nil && exists
}

// GetTelegramIDByPhone — чат, в который можно написать человеку, если он
// поделился номером с ботом. Нужно, чтобы отправлять код подтверждения
// в Telegram вместо SMS: это бесплатно и доходит мгновенно.
func (r *TelegramRepo) GetTelegramIDByPhone(ctx context.Context, phone string) (int64, bool) {
	var id int64
	err := r.db.Pool.QueryRow(ctx,
		`SELECT telegram_id FROM telegram_contacts
		  WHERE regexp_replace(phone, '\D', '', 'g') = regexp_replace($1, '\D', '', 'g')
		    AND regexp_replace($1, '\D', '', 'g') <> ''
		  ORDER BY updated_at DESC NULLS LAST LIMIT 1`, phone).Scan(&id)
	if err != nil {
		return 0, false
	}
	return id, true
}

// SaveUsername запоминает ник человека, который уже делился номером с ботом.
// Пустой ник тоже сохраняем: человек мог его убрать.
func (r *TelegramRepo) SaveUsername(ctx context.Context, telegramID int64, username string) error {
	_, err := r.db.Pool.Exec(ctx, `
		UPDATE telegram_contacts SET username = $2, username_at = NOW()
		WHERE telegram_id = $1
		  AND (username <> $2 OR username_at IS NULL OR username_at < NOW() - INTERVAL '1 day')`, telegramID, username)
	return err
}

// UsernamesToCheck — чьи ники ещё не узнавали или сверяли давно.
func (r *TelegramRepo) UsernamesToCheck(ctx context.Context, olderThan time.Duration, limit int) ([]int64, error) {
	rows, err := r.db.Pool.Query(ctx, `
		SELECT telegram_id FROM telegram_contacts
		WHERE username_at IS NULL OR username_at < $1
		ORDER BY username_at NULLS FIRST LIMIT $2`, time.Now().Add(-olderThan), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// MarkUsernameChecked — Telegram чат не отдал (человек удалил аккаунт или бота):
// известный ник не трогаем, но до следующей сверки больше не спрашиваем.
func (r *TelegramRepo) MarkUsernameChecked(ctx context.Context, telegramID int64) error {
	_, err := r.db.Pool.Exec(ctx, `UPDATE telegram_contacts SET username_at = NOW() WHERE telegram_id = $1`, telegramID)
	return err
}
