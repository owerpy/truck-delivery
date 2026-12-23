package order

import (
	"context"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/truck-delivery/platform/internal/domain/entity"
	"go.uber.org/zap"
)

// StaleSource — правило для зависших заявок и журнал, куда пишется каждое закрытие.
type StaleSource interface {
	StaleRule(ctx context.Context) (int, error)
	StaleOrderIDs(ctx context.Context, days int, now time.Time) ([]uuid.UUID, error)
	AuditAdd(ctx context.Context, actorID uuid.UUID, action, targetID string, details map[string]any) error
}

func daysWord(n int) string {
	if n%10 >= 2 && n%10 <= 4 && (n%100 < 10 || n%100 >= 20) {
		return strconv.Itoa(n) + " дня"
	}
	if n%10 == 1 && n%100 != 11 {
		return strconv.Itoa(n) + " день"
	}
	return strconv.Itoa(n) + " дней"
}

// RunStale — один проход: заявки, которые ищут водителя дольше срока из правила,
// закрываются, заказчик получает уведомление, в журнал идёт запись.
// Правило выключено (0 дней) — ничего не делает. Возвращает число закрытых.
func RunStale(ctx context.Context, uc UseCase, src StaleSource, n Notifier, log *zap.Logger) int {
	days, err := src.StaleRule(ctx)
	if err != nil || days <= 0 {
		return 0
	}
	ids, err := src.StaleOrderIDs(ctx, days, time.Now())
	if err != nil {
		if log != nil {
			log.Warn("зависшие заявки: не удалось получить список", zap.Error(err))
		}
		return 0
	}
	closed := 0
	for _, id := range ids {
		o, _ := uc.GetByID(ctx, id, uuid.Nil, entity.RoleAdmin)
		if err := uc.Cancel(ctx, id, uuid.Nil, entity.RoleAdmin); err != nil {
			if log != nil {
				log.Warn("зависшая заявка не закрыта", zap.String("order", id.String()), zap.Error(err))
			}
			continue
		}
		closed++
		_ = src.AuditAdd(ctx, uuid.Nil, "AUTO stale-cancel", id.String(), map[string]any{"days": days})
		if n != nil && o != nil {
			n.NotifyUser(ctx, o.CustomerID, "Заявка закрыта",
				"Водитель не нашёлся за "+daysWord(days)+", заявка закрыта. Если груз ещё нужно везти, создайте её заново.",
				map[string]string{"order_id": id.String(), "type": "order_stale_cancelled", "open": "order:" + id.String()})
		}
	}
	return closed
}

// StartStaleWorker — проверка зависших заявок раз в tick (по умолчанию раз в час).
func StartStaleWorker(ctx context.Context, uc UseCase, src StaleSource, n Notifier, log *zap.Logger, tick time.Duration) {
	if tick <= 0 {
		tick = time.Hour
	}
	go func() {
		t := time.NewTicker(tick)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				if k := RunStale(ctx, uc, src, n, log); k > 0 && log != nil {
					log.Info("зависшие заявки закрыты", zap.Int("кол-во", k))
				}
			}
		}
	}()
}
