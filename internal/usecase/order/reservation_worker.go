package order

import (
	"context"
	"strconv"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"
)

// Notifier — push + Telegram (notification.UseCase).
type Notifier interface {
	NotifyUser(ctx context.Context, userID uuid.UUID, title, body string, data map[string]string)
}

// RunReservations — один проход: просроченные брони подтвердить или вернуть в поиск
// и сообщить обоим. Возвращает, сколько броней обработано.
func RunReservations(ctx context.Context, uc UseCase, n Notifier, log *zap.Logger) int {
	events, err := uc.ExpireReservations(ctx)
	if err != nil && log != nil {
		log.Warn("брони: ошибка обработки", zap.Error(err))
	}
	if n == nil {
		return len(events)
	}
	for _, e := range events {
		id := e.Order.ID.String()
		open := "order:" + id
		if e.Confirmed {
			n.NotifyUser(ctx, e.Order.CustomerID, "Водитель подтверждён",
				"Вы не ответили за 15 минут — водитель подтверждён по вашей цене. Он скоро выедет.",
				map[string]string{"order_id": id, "type": "reservation_auto_confirmed", "open": open})
			if e.Driver != nil {
				n.NotifyUser(ctx, e.Driver.UserID, "✅ Заявка ваша",
					"Заказчик не ответил — бронь подтверждена автоматически. Можно выезжать за грузом.",
					map[string]string{"order_id": id, "type": "reservation_confirmed", "open": open})
			}
			continue
		}
		n.NotifyUser(ctx, e.Order.CustomerID, "Предложение водителя истекло",
			"Вы не ответили за 15 минут — заявка снова в поиске по вашей цене.",
			map[string]string{"order_id": id, "type": "reservation_expired", "open": open})
		if e.Driver != nil {
			n.NotifyUser(ctx, e.Driver.UserID, "Заказчик не ответил",
				"Бронь со своей ценой истекла, заявка вернулась в поиск. Посмотрите другие грузы.",
				map[string]string{"order_id": id, "type": "reservation_expired", "open": "home"})
		}
	}
	return len(events)
}

// StartReservationWorker — проверка броней раз в tick (по умолчанию 30 с).
func StartReservationWorker(ctx context.Context, uc UseCase, n Notifier, log *zap.Logger, tick time.Duration) {
	if tick <= 0 {
		tick = 30 * time.Second
	}
	go func() {
		t := time.NewTicker(tick)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				if k := RunReservations(ctx, uc, n, log); k > 0 && log != nil {
					log.Info("брони обработаны", zap.String("кол-во", strconv.Itoa(k)))
				}
			}
		}
	}()
}
