package repository

import (
	"context"

	"github.com/google/uuid"
	"github.com/truck-delivery/platform/internal/domain/entity"
)

type DriverRepository interface {
	Create(ctx context.Context, profile *entity.DriverProfile) error
	GetByID(ctx context.Context, id uuid.UUID) (*entity.DriverProfile, error)
	GetByUserID(ctx context.Context, userID uuid.UUID) (*entity.DriverProfile, error)
	GetByIDs(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]*entity.DriverProfile, error)
	Update(ctx context.Context, profile *entity.DriverProfile) error

	// FindAvailable возвращает доступных водителей отсортированных по расстоянию
	// от точки загрузки, с учётом параметров груза
	FindAvailable(ctx context.Context, filter DriverAvailableFilter) ([]*DriverCandidate, error)
}

type DriverAvailableFilter struct {
	LoadLat     float64
	LoadLng     float64
	VehicleType entity.VehicleType
	WeightKg    float64
	VolumeM3    float64
	Limit       int
}

// DriverCandidate — водитель + его ТС + расстояние до точки загрузки
type DriverCandidate struct {
	Driver    *entity.DriverProfile
	Vehicle   *entity.Vehicle
	User      *entity.User
	DistanceM float64 // метры
	Rating    float64
}
