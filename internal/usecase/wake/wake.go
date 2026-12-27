package wake

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"

	"github.com/truck-delivery/platform/internal/domain/repository"
	"github.com/truck-delivery/platform/pkg/fcm"
)

const (
	// Как часто проверяем «замолчавших» водителей.
	Interval = 60 * time.Second
	// От активного водителя нет точек дольше этого срока → будим push'ем.
	StaleAfter = 3 * time.Minute
	// Не чаще одного пробуждения на водителя за этот период (без спама).
	ResendCooldown = 5 * time.Minute
)

// Pusher — минимальный интерфейс отправителя FCM (реализует pkg/fcm.Sender).
type Pusher interface {
	SendData(ctx context.Context, token string, data map[string]string) error
	Enabled() bool
}

// Worker периодически будит водителей, чьё приложение перестало слать точки
// во время активного рейса (система убила его в фоне). Тихий high-priority push
// «оживляет» приложение, оно возобновляет отправку локации.
type Worker struct {
	geoRepo repository.GeoRepository
	push    Pusher
	log     *zap.Logger

	// Forget — убрать токен телефона, где приложения больше нет.
	Forget func(ctx context.Context, token string) error

	mu       sync.Mutex
	lastSent map[uuid.UUID]time.Time // ключ — userID водителя
}

func New(geoRepo repository.GeoRepository, push Pusher, log *zap.Logger) *Worker {
	return &Worker{
		geoRepo:  geoRepo,
		push:     push,
		log:      log,
		lastSent: make(map[uuid.UUID]time.Time),
	}
}

func (w *Worker) Start(ctx context.Context) {
	// Без настроенного FCM будить нечем — не запускаем воркер.
	if w.push == nil || !w.push.Enabled() {
		if w.log != nil {
			w.log.Info("wake worker disabled: FCM not configured")
		}
		return
	}
	go func() {
		ticker := time.NewTicker(Interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				w.runOnce(ctx)
			}
		}
	}()
}

func (w *Worker) runOnce(ctx context.Context) {
	drivers, err := w.geoRepo.GetStaleActiveDrivers(ctx, StaleAfter)
	if err != nil {
		if w.log != nil {
			w.log.Warn("wake worker: query failed", zap.Error(err))
		}
		return
	}
	now := time.Now()
	for _, d := range drivers {
		if !w.shouldSend(d.UserID, now) {
			continue
		}
		data := map[string]string{
			"type":     "resume_tracking",
			"order_id": d.OrderID.String(),
		}
		// Тихий wake — только данные, без уведомления в шторке.
		if err := w.push.SendData(ctx, d.FCMToken, data); err != nil {
			// Приложение удалено: без этого стучались бы в мёртвый телефон каждую минуту.
			if errors.Is(err, fcm.ErrGone) && w.Forget != nil && w.Forget(ctx, d.FCMToken) == nil {
				continue
			}
			if w.log != nil {
				w.log.Warn("wake worker: push failed",
					zap.String("user", d.UserID.String()), zap.Error(err))
			}
			continue
		}
		w.markSent(d.UserID, now)
	}
}

func (w *Worker) shouldSend(userID uuid.UUID, now time.Time) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	last, ok := w.lastSent[userID]
	return !ok || now.Sub(last) >= ResendCooldown
}

func (w *Worker) markSent(userID uuid.UUID, now time.Time) {
	w.mu.Lock()
	w.lastSent[userID] = now
	w.mu.Unlock()
}
