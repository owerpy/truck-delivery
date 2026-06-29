package fleet

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/truck-delivery/platform/internal/domain/entity"
	"github.com/truck-delivery/platform/internal/domain/repository"
)

// DashboardStats — агрегаты для главного экрана автопарка.
// Денежные суммы намеренно НЕ включены.
type DashboardStats struct {
	TrucksTotal    int `json:"trucks_total"`
	DriversTotal   int `json:"drivers_total"`
	InTrip         int `json:"in_trip"`
	Free           int `json:"free"`
	TripsThisMonth int `json:"trips_this_month"`
}

// DashboardProvider расширяет fleet usecase методом дашборда.
// Реализуется тем же fleetUseCase, но вынесено отдельным файлом,
// чтобы не разрастался основной usecase.
func (uc *fleetUseCase) GetDashboard(ctx context.Context, ownerID uuid.UUID, orderRepo repository.OrderRepository) (*DashboardStats, error) {
	fleet, err := uc.fleetRepo.GetByOwnerID(ctx, ownerID)
	if err != nil {
		return nil, err
	}

	drivers, err := uc.fleetRepo.GetDrivers(ctx, fleet.ID)
	if err != nil {
		return nil, err
	}
	vehicles, err := uc.fleetRepo.GetVehicles(ctx, fleet.ID)
	if err != nil {
		return nil, err
	}

	stats := &DashboardStats{
		TrucksTotal:  len(vehicles),
		DriversTotal: len(drivers),
	}

	driverIDs := make([]uuid.UUID, 0, len(drivers))
	for _, d := range drivers {
		driverIDs = append(driverIDs, d.ID)
	}

	// В рейсе: активные заявки одним запросом вместо запроса на каждого водителя.
	if active, aerr := orderRepo.ActiveByDriverIDs(ctx, driverIDs); aerr == nil {
		for _, o := range active {
			if o.Status == entity.OrderStatusInProgress {
				stats.InTrip++
			}
		}
	}

	// Завершённые рейсы за текущий месяц — одним агрегатным запросом.
	if n, cerr := orderRepo.CompletedCountByDriverIDsInMonth(ctx, driverIDs, time.Now()); cerr == nil {
		stats.TripsThisMonth = n
	}

	stats.Free = stats.DriversTotal - stats.InTrip
	if stats.Free < 0 {
		stats.Free = 0
	}

	return stats, nil
}
