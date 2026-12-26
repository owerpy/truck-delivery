package order

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/truck-delivery/platform/pkg/logger"
	"go.uber.org/zap"
)

const WaitingRatePerMinute = 1000.0

type WaitingResult struct {
	Minutes      int     `json:"minutes"`
	SurchargeUzs float64 `json:"surcharge_uzs"`
}

func (uc *orderUseCase) StartWaiting(ctx context.Context, orderID, driverUserID uuid.UUID) error {
	order, err := uc.orderRepo.GetByID(ctx, orderID)
	if err != nil {
		return err
	}
	profile, err := uc.driverProfile(ctx, driverUserID)
	if err != nil {
		return fmt.Errorf("forbidden")
	}
	if order.AssignedDriverID == nil || *order.AssignedDriverID != profile.ID {
		return fmt.Errorf("forbidden")
	}
	if order.WaitingStartedAt != nil {
		return fmt.Errorf("waiting already started")
	}
	now := time.Now()
	order.WaitingStartedAt = &now
	logger.Info("waiting started", zap.String("order_id", orderID.String()))
	return uc.orderRepo.Update(ctx, order)
}

func (uc *orderUseCase) StopWaiting(ctx context.Context, orderID, driverUserID uuid.UUID) (*WaitingResult, error) {
	order, err := uc.orderRepo.GetByID(ctx, orderID)
	if err != nil {
		return nil, err
	}
	profile, err := uc.driverProfile(ctx, driverUserID)
	if err != nil {
		return nil, fmt.Errorf("forbidden")
	}
	if order.AssignedDriverID == nil || *order.AssignedDriverID != profile.ID {
		return nil, fmt.Errorf("forbidden")
	}
	if order.WaitingStartedAt == nil {
		return nil, fmt.Errorf("waiting not started")
	}
	minutes := time.Since(*order.WaitingStartedAt).Minutes()
	surcharge := minutes * WaitingRatePerMinute
	order.WaitingMinutes = int(minutes)
	order.WaitingSurchargeUzs = surcharge
	if order.TotalCost != nil {
		total := *order.TotalCost + surcharge
		order.TotalCost = &total
	}
	// У договорной заявки цены нет: доплата за простой остаётся отдельной строкой,
	// иначе она выглядела бы как цена всего рейса.
	order.WaitingStartedAt = nil
	if err := uc.orderRepo.Update(ctx, order); err != nil {
		return nil, err
	}
	logger.Info("waiting stopped", zap.Float64("minutes", minutes), zap.Float64("surcharge", surcharge))
	return &WaitingResult{Minutes: int(minutes), SurchargeUzs: surcharge}, nil
}
