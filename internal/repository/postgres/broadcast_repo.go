package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/truck-delivery/platform/internal/domain/entity"
)

// BroadcastRepo – рассылки водителям.
type BroadcastRepo struct{ db *DB }

func NewBroadcastRepo(db *DB) *BroadcastRepo { return &BroadcastRepo{db: db} }

// broadcastAudience – кому писать. Телефон считаем по токену, а не по аккаунту:
// с одного телефона бывают зарегистрированы сотни водителей, уведомление ему нужно одно.
// На телефон – тем, кто не заходил неделю; в бот – водителям, у которых есть только Telegram.
// Кто отключил сообщения о грузах, не получает ничего.
const broadcastAudience = `
	WITH d AS (
		SELECT u.id, COALESCE(u.fcm_token, '') AS token, u.telegram_id, u.last_seen_at
		FROM users u
		WHERE u.role = 'driver' AND u.deleted_at IS NULL AND u.status <> 'blocked'
		  AND NOT EXISTS (SELECT 1 FROM user_engagement e WHERE e.user_id = u.id AND NOT e.board_alerts)
	), phones AS (
		SELECT DISTINCT ON (d.token) d.id, d.token, d.telegram_id FROM d
		WHERE d.token <> '' AND NOT EXISTS (
			SELECT 1 FROM users x WHERE x.fcm_token = d.token AND x.last_seen_at > NOW() - INTERVAL '7 days')
		ORDER BY d.token, d.last_seen_at DESC NULLS LAST, d.id
	), chats AS (
		SELECT DISTINCT ON (d.telegram_id) d.id FROM d
		WHERE d.telegram_id IS NOT NULL AND d.token = ''
		  AND NOT EXISTS (SELECT 1 FROM d x WHERE x.telegram_id = d.telegram_id AND x.token <> '')
		ORDER BY d.telegram_id, d.last_seen_at DESC NULLS LAST, d.id
	)
	SELECT id, 'push' AS channel FROM phones UNION ALL SELECT id, 'tg' FROM chats`

// Audience – сколько адресатов сейчас: на телефон и в бот.
func (r *BroadcastRepo) Audience(ctx context.Context) (push, tg int, err error) {
	err = r.db.Pool.QueryRow(ctx, `SELECT COUNT(*) FILTER (WHERE channel = 'push'), COUNT(*) FILTER (WHERE channel = 'tg')
		FROM (`+broadcastAudience+`) a`).Scan(&push, &tg)
	return
}

// Loads – новые грузы за сутки и три области, откуда их больше всего.
func (r *BroadcastRepo) Loads(ctx context.Context) (n int, regions []string, err error) {
	const fresh = `kind = 'cargo' AND created_at > NOW() - INTERVAL '24 hours'`
	if err = r.db.Pool.QueryRow(ctx, `SELECT COUNT(*) FROM board_ads WHERE `+fresh).Scan(&n); err != nil {
		return
	}
	rows, err := r.db.Pool.Query(ctx, `SELECT from_region FROM board_ads WHERE `+fresh+` AND from_country = 'UZ' AND COALESCE(from_region, '') <> ''
		GROUP BY 1 ORDER BY COUNT(*) DESC, 1 LIMIT 3`)
	if err != nil {
		return
	}
	defer rows.Close()
	for rows.Next() {
		var s string
		if err = rows.Scan(&s); err != nil {
			return
		}
		regions = append(regions, s)
	}
	return n, regions, rows.Err()
}

// Schedule ставит рассылку. false – одна уже ждёт или идёт.
func (r *BroadcastRepo) Schedule(ctx context.Context, uz, ru string, at time.Time, by uuid.UUID) (bool, error) {
	_, err := r.db.Pool.Exec(ctx, `INSERT INTO broadcasts (text_uz, text_ru, send_at, created_by) VALUES ($1, $2, $3, $4)`, uz, ru, at, by)
	var pe *pgconn.PgError
	if errors.As(err, &pe) && pe.Code == "23505" {
		return false, nil
	}
	return err == nil, err
}

// Cancel отменяет, если ещё не началась.
func (r *BroadcastRepo) Cancel(ctx context.Context, id uuid.UUID) (bool, error) {
	tag, err := r.db.Pool.Exec(ctx, `UPDATE broadcasts SET status = 'cancelled', finished_at = NOW() WHERE id = $1 AND status = 'scheduled'`, id)
	return err == nil && tag.RowsAffected() == 1, err
}

const broadcastCols = `b.id, b.text_uz, b.text_ru, b.send_at, b.status, b.loads, b.started_at, b.finished_at`

func scanBroadcast(row pgx.Row, b *entity.Broadcast, more ...any) error {
	return row.Scan(append([]any{&b.ID, &b.TextUz, &b.TextRu, &b.SendAt, &b.Status, &b.Loads, &b.StartedAt, &b.FinishedAt}, more...)...)
}

// List – последние рассылки с итогом.
func (r *BroadcastRepo) List(ctx context.Context) ([]entity.Broadcast, error) {
	rows, err := r.db.Pool.Query(ctx, `
		SELECT `+broadcastCols+`,
			COUNT(*) FILTER (WHERE x.status = 'sent' AND x.channel = 'push'),
			COUNT(*) FILTER (WHERE x.status = 'sent' AND x.channel = 'tg'),
			COUNT(*) FILTER (WHERE x.status = 'gone'),
			COUNT(*) FILTER (WHERE x.status IN ('failed', 'trying') AND b.status = 'done'),
			COUNT(DISTINCT x.user_id) FILTER (WHERE x.status = 'sent' AND u.last_seen_at > x.sent_at)
		FROM broadcasts b
		LEFT JOIN broadcast_recipients x ON x.broadcast_id = b.id
		LEFT JOIN users u ON u.id = x.user_id
		GROUP BY b.id ORDER BY b.created_at DESC LIMIT 20`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []entity.Broadcast{}
	for rows.Next() {
		var b entity.Broadcast
		if err := scanBroadcast(rows, &b, &b.Push, &b.Telegram, &b.Gone, &b.Failed, &b.Returned); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

func (r *BroadcastRepo) one(ctx context.Context, q string, args ...any) (*entity.Broadcast, error) {
	var b entity.Broadcast
	err := scanBroadcast(r.db.Pool.QueryRow(ctx, q, args...), &b)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &b, nil
}

// Due – рассылка, которой пора идти, или та, что прервалась перезапуском.
func (r *BroadcastRepo) Due(ctx context.Context, now time.Time) (*entity.Broadcast, error) {
	return r.one(ctx, `SELECT `+broadcastCols+` FROM broadcasts b
		WHERE b.status = 'sending' OR b.status = 'scheduled' AND b.send_at <= $1 LIMIT 1`, now)
}

// Begin закрепляет текст, число грузов и список адресатов. Одной транзакцией:
// либо рассылка началась целиком, либо не начиналась. false – её уже отменили.
func (r *BroadcastRepo) Begin(ctx context.Context, id uuid.UUID, uz, ru string, loads int) (bool, error) {
	tx, err := r.db.Pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	tag, err := tx.Exec(ctx, `UPDATE broadcasts SET status = 'sending', started_at = NOW(), text_uz = $2, text_ru = $3, loads = $4
		WHERE id = $1 AND status = 'scheduled'`, id, uz, ru, loads)
	if err != nil || tag.RowsAffected() == 0 {
		return false, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO broadcast_recipients (broadcast_id, user_id, channel)
		SELECT $1, a.id, a.channel FROM (`+broadcastAudience+`) a ON CONFLICT DO NOTHING`, id); err != nil {
		return false, err
	}
	return true, tx.Commit(ctx)
}

// Finish – 'done' или 'missed'.
func (r *BroadcastRepo) Finish(ctx context.Context, id uuid.UUID, status string) error {
	_, err := r.db.Pool.Exec(ctx, `UPDATE broadcasts SET status = $2, finished_at = NOW() WHERE id = $1 AND status IN ('scheduled', 'sending')`, id, status)
	return err
}

// Next берёт следующего адресата и сразу помечает: если сервер упадёт посреди отправки,
// второй раз этому человеку не напишем. nil – все обработаны.
func (r *BroadcastRepo) Next(ctx context.Context, id uuid.UUID) (*entity.BroadcastTarget, error) {
	var t entity.BroadcastTarget
	err := r.db.Pool.QueryRow(ctx, `
		UPDATE broadcast_recipients x SET status = 'trying'
		FROM users u
		WHERE u.id = x.user_id AND (x.broadcast_id, x.user_id, x.channel) = (
			SELECT broadcast_id, user_id, channel FROM broadcast_recipients
			WHERE broadcast_id = $1 AND status = 'queued' ORDER BY channel, user_id LIMIT 1 FOR UPDATE SKIP LOCKED)
		RETURNING x.user_id, x.channel, COALESCE(u.fcm_token, ''), COALESCE(u.telegram_id, 0)`, id).
		Scan(&t.UserID, &t.Channel, &t.Token, &t.TelegramID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return &t, err
}

// Mark – чем закончилось. Телефон с удалённым приложением забываем, а если у водителя
// есть Telegram, ставим его в очередь на бот.
func (r *BroadcastRepo) Mark(ctx context.Context, id uuid.UUID, t *entity.BroadcastTarget, status string) error {
	if _, err := r.db.Pool.Exec(ctx, `UPDATE broadcast_recipients SET status = $4, sent_at = CASE WHEN $4 = 'sent' THEN NOW() END
		WHERE broadcast_id = $1 AND user_id = $2 AND channel = $3`, id, t.UserID, t.Channel, status); err != nil {
		return err
	}
	if status != "gone" || t.Channel != "push" {
		return nil
	}
	if err := r.ForgetToken(ctx, t.Token); err != nil || t.TelegramID == 0 {
		return err
	}
	_, err := r.db.Pool.Exec(ctx, `INSERT INTO broadcast_recipients (broadcast_id, user_id, channel)
		SELECT $1, $2, 'tg' WHERE NOT EXISTS (
			SELECT 1 FROM broadcast_recipients x JOIN users u ON u.id = x.user_id
			WHERE x.broadcast_id = $1 AND x.channel = 'tg' AND u.telegram_id = $3)
		ON CONFLICT DO NOTHING`, id, t.UserID, t.TelegramID)
	return err
}

// ForgetToken – Google ответил, что приложения на этом телефоне больше нет.
func (r *BroadcastRepo) ForgetToken(ctx context.Context, token string) error {
	if token == "" {
		return nil
	}
	_, err := r.db.Pool.Exec(ctx, `UPDATE users SET fcm_token = '' WHERE fcm_token = $1`, token)
	return err
}
