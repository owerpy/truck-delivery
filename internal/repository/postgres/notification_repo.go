package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
)

// Notification — запись в ленте уведомлений пользователя.
type Notification struct {
	ID        uuid.UUID  `json:"id"`
	Title     string     `json:"title"`
	Body      string     `json:"body"`
	Open      string     `json:"open"`
	CreatedAt time.Time  `json:"created_at"`
	ReadAt    *time.Time `json:"read_at"`
}

// NotificationRepo — лента уведомлений (колокольчик в приложении и мини-аппе).
type NotificationRepo struct{ db *DB }

func NewNotificationRepo(db *DB) *NotificationRepo { return &NotificationRepo{db: db} }

// Keep — сколько дней храним уведомления.
const notificationKeepDays = 60

func (r *NotificationRepo) Add(ctx context.Context, userID uuid.UUID, title, body, open string) error {
	if _, err := r.db.Pool.Exec(ctx,
		`INSERT INTO user_notifications (user_id, title, body, open) VALUES ($1, $2, $3, $4)`,
		userID, title, body, open); err != nil {
		return fmt.Errorf("NotificationRepo.Add: %w", err)
	}
	_, _ = r.db.Pool.Exec(ctx,
		`DELETE FROM user_notifications WHERE user_id=$1 AND created_at < NOW() - make_interval(days => $2)`,
		userID, notificationKeepDays)
	return nil
}

// List — последние уведомления и число непрочитанных.
func (r *NotificationRepo) List(ctx context.Context, userID uuid.UUID, limit int) ([]Notification, int, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	rows, err := r.db.Pool.Query(ctx,
		`SELECT id, title, body, open, created_at, read_at FROM user_notifications
		  WHERE user_id=$1 ORDER BY created_at DESC LIMIT $2`, userID, limit)
	if err != nil {
		return nil, 0, fmt.Errorf("NotificationRepo.List: %w", err)
	}
	defer rows.Close()
	out := []Notification{}
	for rows.Next() {
		var n Notification
		if err := rows.Scan(&n.ID, &n.Title, &n.Body, &n.Open, &n.CreatedAt, &n.ReadAt); err != nil {
			return nil, 0, err
		}
		out = append(out, n)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	unread, err := r.Unread(ctx, userID)
	return out, unread, err
}

func (r *NotificationRepo) Unread(ctx context.Context, userID uuid.UUID) (int, error) {
	var n int
	err := r.db.Pool.QueryRow(ctx,
		`SELECT COUNT(*) FROM user_notifications WHERE user_id=$1 AND read_at IS NULL`, userID).Scan(&n)
	return n, err
}

// MarkRead — одно уведомление (id) или все (id == nil) прочитаны.
func (r *NotificationRepo) MarkRead(ctx context.Context, userID uuid.UUID, id *uuid.UUID) error {
	var err error
	if id == nil {
		_, err = r.db.Pool.Exec(ctx,
			`UPDATE user_notifications SET read_at=NOW() WHERE user_id=$1 AND read_at IS NULL`, userID)
	} else {
		_, err = r.db.Pool.Exec(ctx,
			`UPDATE user_notifications SET read_at=NOW() WHERE user_id=$1 AND id=$2 AND read_at IS NULL`, userID, *id)
	}
	if err != nil {
		return fmt.Errorf("NotificationRepo.MarkRead: %w", err)
	}
	return nil
}
