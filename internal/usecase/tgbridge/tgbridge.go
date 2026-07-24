// Package tgbridge принимает Live Location из Telegram-бота и кладёт точки
// в общий трекинг (geo_snapshots) — фоновый трекинг водителя через Telegram.
package tgbridge

import (
	"context"

	"go.uber.org/zap"

	"github.com/truck-delivery/platform/internal/domain/entity"
	"github.com/truck-delivery/platform/internal/domain/repository"
)

type Bridge struct {
	tgRepo     repository.TelegramRepository
	driverRepo repository.DriverRepository
	orderRepo  repository.OrderRepository
	geoRepo    repository.GeoRepository
	log        *zap.Logger
}

func New(tg repository.TelegramRepository, d repository.DriverRepository,
	o repository.OrderRepository, g repository.GeoRepository, log *zap.Logger) *Bridge {
	return &Bridge{tgRepo: tg, driverRepo: d, orderRepo: o, geoRepo: g, log: log}
}

// HandleLocation вызывается ботом на каждую точку (message/edited_message.location).
func (b *Bridge) HandleLocation(ctx context.Context, telegramID int64, lat, lng, accuracy float64) {
	// Грубые фиксы отбрасываем (как в приложении).
	if accuracy > 150 {
		return
	}
	user, err := b.tgRepo.GetUserByTelegramAndRole(ctx, telegramID, entity.RoleDriver)
	if err != nil || user == nil {
		return // это не водитель — точка не нужна
	}
	profile, err := b.driverRepo.GetByUserID(ctx, user.ID)
	if err != nil || profile == nil {
		return
	}
	orderID, _ := b.orderRepo.GetActiveIDByDriver(ctx, profile.ID)
	snap := entity.NewLocationSnapshot(profile.ID, orderID, lat, lng, accuracy)
	if err := b.geoRepo.SaveSnapshot(ctx, snap); err != nil && b.log != nil {
		b.log.Warn("tgbridge: save snapshot failed", zap.Error(err))
	}
}
