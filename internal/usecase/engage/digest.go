package engage

import (
	"context"
	"time"

	"go.uber.org/zap"
)

// StartDigest — утренняя сводка: в 08:00 по Ташкенту водителям и автопаркам
// с сохранёнными маршрутами приходит «по вашим маршрутам N новых грузов».
// Отправка помечается в базе, поэтому повторный запуск в тот же день ничего не шлёт.
func (s *Service) StartDigest(ctx context.Context, log *zap.Logger) {
	go func() {
		t := time.NewTicker(10 * time.Minute)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				now := s.now().In(s.loc)
				if now.Hour() != digestHour {
					continue
				}
				n := s.RunDigest(ctx, now)
				if log != nil && n > 0 {
					log.Info("утренняя сводка отправлена", zap.Int("users", n))
				}
			}
		}
	}()
}

// RunDigest — один проход сводки за день day. Возвращает число отправленных.
func (s *Service) RunDigest(ctx context.Context, day time.Time) int {
	if s.notify == nil {
		return 0
	}
	users, err := s.repo.UsersWithRoutes(ctx)
	if err != nil {
		return 0
	}
	since := day.AddDate(0, 0, -digestFreshDays)
	sent := 0
	for _, id := range users {
		n, err := s.repo.CountOpenForUser(ctx, id, since)
		if err != nil || n == 0 {
			continue
		}
		ok, err := s.repo.ClaimDigest(ctx, id, day)
		if err != nil || !ok {
			continue
		}
		s.notify.NotifyUser(ctx, id, "☀️ Доброе утро!",
			"По вашим маршрутам "+plural(n, "новый груз", "новых груза", "новых грузов")+". Откройте, пока не забрали.",
			map[string]string{"type": "digest", "open": "home"})
		sent++
	}
	return sent
}
