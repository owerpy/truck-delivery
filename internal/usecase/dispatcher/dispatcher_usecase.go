package dispatcher

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/truck-delivery/platform/internal/domain/entity"
	"github.com/truck-delivery/platform/internal/domain/repository"
)

type UseCase interface {
	GetPendingOrders(ctx context.Context) ([]*entity.Order, error)
	AssignDriver(ctx context.Context, orderID, driverUserID uuid.UUID) error
	GetActiveDrivers(ctx context.Context) ([]*DriverInfo, error)
}

type DriverInfo struct {
	DriverID    uuid.UUID          `json:"driver_id"`
	UserID      uuid.UUID          `json:"user_id"`
	VehicleType entity.VehicleType `json:"vehicle_type"`
	Lat         float64            `json:"lat"`
	Lng         float64            `json:"lng"`
	UpdatedAt   time.Time          `json:"updated_at"`
}

type dispatcherUseCase struct {
	orderRepo  repository.OrderRepository
	driverRepo repository.DriverRepository
	geoRepo    repository.GeoRepository
}

func New(orderRepo repository.OrderRepository, driverRepo repository.DriverRepository, geoRepo repository.GeoRepository) UseCase {
	return &dispatcherUseCase{orderRepo: orderRepo, driverRepo: driverRepo, geoRepo: geoRepo}
}

func (uc *dispatcherUseCase) GetPendingOrders(ctx context.Context) ([]*entity.Order, error) {
	status := entity.OrderStatusSearching
	orders, _, err := uc.orderRepo.List(ctx, repository.OrderFilter{Status: &status, Limit: 100})
	return orders, err
}

func (uc *dispatcherUseCase) AssignDriver(ctx context.Context, orderID, driverUserID uuid.UUID) error {
	order, err := uc.orderRepo.GetByID(ctx, orderID)
	if err != nil { return err }
	prev := order.Status
	order.AssignedDriverID = &driverUserID
	if err := order.Transition(entity.OrderStatusDriverPicked); err != nil { return err }
	if err := uc.orderRepo.Update(ctx, order); err != nil { return err }
	return uc.orderRepo.LogStatusChange(ctx, order.ID, prev, entity.OrderStatusDriverPicked)
}

func (uc *dispatcherUseCase) GetActiveDrivers(ctx context.Context) ([]*DriverInfo, error) {
	drivers, err := uc.driverRepo.FindAvailable(ctx, repository.DriverAvailableFilter{Limit: 200})
	if err != nil { return nil, err }
	result := make([]*DriverInfo, 0, len(drivers))
	for _, d := range drivers {
		info := &DriverInfo{
			DriverID:    d.Driver.ID,
			UserID:      d.Driver.UserID,
			VehicleType: d.Vehicle.Type,
		}
		if loc, err := uc.geoRepo.GetLatestByDriverID(ctx, d.Driver.ID); err == nil && loc != nil {
			info.Lat, info.Lng, info.UpdatedAt = loc.Lat, loc.Lng, loc.CreatedAt
		}
		result = append(result, info)
	}
	return result, nil
}
