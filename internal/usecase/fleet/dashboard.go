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

	now := time.Now()
	inProgress := entity.OrderStatusInProgress
	completed := entity.OrderStatusCompleted

	for _, d := range drivers {
		// В рейсе: есть активная заявка in_progress у водителя
		activeFilter := repository.OrderFilter{
			DriverID: &d.ID,
			Status:   &inProgress,
			Limit:    1,
		}
		_, activeCount, lerr := orderRepo.List(ctx, activeFilter)
		if lerr == nil && activeCount > 0 {
			stats.InTrip++
		}

		// Завершённые рейсы за месяц
		doneFilter := repository.OrderFilter{
			DriverID: &d.ID,
			Status:   &completed,
			Limit:    1000,
		}
		orders, _, derr := orderRepo.List(ctx, doneFilter)
		if derr == nil {
			for _, o := range orders {
				if o.CreatedAt.Year() == now.Year() && o.CreatedAt.Month() == now.Month() {
					stats.TripsThisMonth++
				}
			}
		}
	}

	stats.Free = stats.DriversTotal - stats.InTrip
	if stats.Free < 0 {
		stats.Free = 0
	}

	return stats, nil
}
