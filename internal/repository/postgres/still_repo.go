package postgres

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/truck-delivery/platform/internal/domain/entity"
)

// quietSince – с какого времени по заявке ничего не происходит: ни изменений,
// ни ответа "ещё нужна". До назначенного дня погрузки заявка не считается старой.
const quietSince = `GREATEST(created_at, updated_at, COALESCE(still_at, created_at), COALESCE(scheduled_at, created_at))`

const (
	// StillWait – сколько ждём ответа, прежде чем закрыть заявку.
	StillWait = 24 * time.Hour
	// stillFresh – вопрос старше этого не считается: правило выключали или сервер стоял.
	stillFresh = 72 * time.Hour
)

func (r *OverviewRepo) orderIDs(ctx context.Context, where string, args ...any) ([]uuid.UUID, error) {
	rows, err := r.db.Pool.Query(ctx, `SELECT id FROM orders WHERE `+where+` ORDER BY created_at LIMIT 200`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// StaleToAsk – заявки без водителя дольше days дней, по которым ещё не спрашивали.
func (r *OverviewRepo) StaleToAsk(ctx context.Context, days int, now time.Time) ([]uuid.UUID, error) {
	return r.orderIDs(ctx, `status IN ('created', 'searching') AND `+quietSince+` < $1
		AND (still_asked_at IS NULL OR still_asked_at < $2)`,
		now.Add(-time.Duration(days)*24*time.Hour), now.Add(-stillFresh))
}

// StaleToClose – спросили сутки назад, ответа нет.
func (r *OverviewRepo) StaleToClose(ctx context.Context, days int, now time.Time) ([]uuid.UUID, error) {
	return r.orderIDs(ctx, `status IN ('created', 'searching') AND `+quietSince+` < $1
		AND still_asked_at >= $2 AND still_asked_at <= $3`,
		now.Add(-time.Duration(days)*24*time.Hour), now.Add(-stillFresh), now.Add(-StillWait))
}

// TripsToAsk – рейсы в пути, где quiet ничего не происходит: водитель мог забыть нажать "Доставлено".
func (r *OverviewRepo) TripsToAsk(ctx context.Context, quiet time.Duration, now time.Time) ([]uuid.UUID, error) {
	return r.orderIDs(ctx, `status = 'in_progress' AND `+quietSince+` < $1
		AND (still_asked_at IS NULL OR still_asked_at < $1)`, now.Add(-quiet))
}

// MarkAsked запоминает, что вопрос задан.
func (r *OverviewRepo) MarkAsked(ctx context.Context, id uuid.UUID, now time.Time) error {
	_, err := r.db.Pool.Exec(ctx, `UPDATE orders SET still_asked_at = $2 WHERE id = $1`, id, now)
	return err
}

// StillNeeded – человек ответил, что заявка или рейс в силе. false – статус уже другой.
func (r *OverviewRepo) StillNeeded(ctx context.Context, id uuid.UUID, statuses ...string) (bool, error) {
	tag, err := r.db.Pool.Exec(ctx, `
		UPDATE orders SET still_at = NOW(), still_asked_at = NULL WHERE id = $1 AND status = ANY($2)`, id, statuses)
	return err == nil && tag.RowsAffected() == 1, err
}

// UserByTelegram – пользователь этой роли, привязанный к аккаунту Telegram.
func (r *TelegramRepo) UserByTelegram(ctx context.Context, telegramID int64, role entity.Role) (*entity.User, error) {
	return r.GetUserByTelegramAndRole(ctx, telegramID, role)
}

// DriverUser – чей это профиль водителя.
func (r *TelegramRepo) DriverUser(ctx context.Context, profileID uuid.UUID) (uuid.UUID, bool) {
	var id uuid.UUID
	err := r.db.Pool.QueryRow(ctx, `SELECT user_id FROM driver_profiles WHERE id = $1`, profileID).Scan(&id)
	return id, err == nil
}

// OwnerChats – чаты владельцев панели: туда бот пишет, если что-то сломалось.
// Только те, кто уже открывал панель из бота.
func (r *OverviewRepo) OwnerChats(ctx context.Context) ([]int64, error) {
	rows, err := r.db.Pool.Query(ctx, `
		SELECT t.telegram_id FROM staff_telegram t
		JOIN admin_staff s ON s.user_id = t.user_id AND s.staff_role = 'owner'
		WHERE t.last_login_at IS NOT NULL ORDER BY 1`)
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

// StaffChat – можно ли этому сотруднику слать файлы в этот чат: аккаунт привязан к нему.
func (r *OverviewRepo) StaffChat(ctx context.Context, userID uuid.UUID, telegramID int64) (bool, error) {
	var ok bool
	err := r.db.Pool.QueryRow(ctx, `
		SELECT EXISTS(SELECT 1 FROM staff_telegram t JOIN admin_staff s ON s.user_id = t.user_id
		              WHERE t.user_id = $1 AND t.telegram_id = $2)`, userID, telegramID).Scan(&ok)
	return ok, err
}

// LastAdAt – когда пришло последнее объявление; nil – доска пуста.
func (r *OverviewRepo) LastAdAt(ctx context.Context) (*time.Time, error) {
	var at *time.Time
	err := r.db.Pool.QueryRow(ctx, `SELECT MAX(created_at) FROM board_ads`).Scan(&at)
	return at, err
}

// AdsSilent – предупредили ли уже, что объявлений нет. Живёт в базе: после выкатки не повторяем.
func (r *OverviewRepo) AdsSilent(ctx context.Context) (bool, error) {
	var v bool
	err := r.db.Pool.QueryRow(ctx, `SELECT COALESCE((SELECT value = 'true'::jsonb FROM admin_settings WHERE key = 'ads_silent'), FALSE)`).Scan(&v)
	return v, err
}

func (r *OverviewRepo) SetAdsSilent(ctx context.Context, v bool) error {
	_, err := r.db.Pool.Exec(ctx, `
		INSERT INTO admin_settings (key, value, updated_at) VALUES ('ads_silent', to_jsonb($1::boolean), NOW())
		ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, updated_at = NOW()`, v)
	return err
}
