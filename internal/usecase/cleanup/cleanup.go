package cleanup

import (
	"context"
	"time"

	"go.uber.org/zap"

	"github.com/truck-delivery/platform/internal/domain/repository"
)

// Периоды хранения данных.
const (
	// Треки водителей старше этого срока удаляются (история поездок не нужна вечно).
	GeoRetention = 14 * 24 * time.Hour
	// Интервал запуска уборки.
	Interval = 1 * time.Hour
)

// Worker — фоновая уборка устаревших данных (треки, использованные OTP).
// Без неё таблицы geo_snapshots и otps растут бесконечно.
type Worker struct {
	geoRepo repository.GeoRepository
	otpRepo repository.OTPRepository
	log     *zap.Logger
}

func New(geoRepo repository.GeoRepository, otpRepo repository.OTPRepository, log *zap.Logger) *Worker {
	return &Worker{geoRepo: geoRepo, otpRepo: otpRepo, log: log}
}

// Start запускает уборку в фоне до отмены ctx.
func (w *Worker) Start(ctx context.Context) {
	go func() {
		// Первый прогон — сразу после старта.
		w.runOnce(ctx)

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
	now := time.Now()

	if err := w.geoRepo.DeleteOlderThan(ctx, now.Add(-GeoRetention)); err != nil {
		w.log.Warn("cleanup: delete old geo snapshots", zap.Error(err))
	}
	// Просроченные коды подтверждения не нужны.
	if err := w.otpRepo.DeleteExpired(ctx, now); err != nil {
		w.log.Warn("cleanup: delete expired otps", zap.Error(err))
	}
}
