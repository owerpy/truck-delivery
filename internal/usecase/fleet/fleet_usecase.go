package fleet

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/truck-delivery/platform/internal/domain/entity"
	domainerrors "github.com/truck-delivery/platform/internal/domain/errors"
	"github.com/truck-delivery/platform/internal/domain/repository"
)

type UseCase interface {
	GetMyFleet(ctx context.Context, ownerID uuid.UUID) (*entity.Fleet, error)
	AddDriver(ctx context.Context, ownerID, driverID uuid.UUID) error
	RemoveDriver(ctx context.Context, ownerID, driverID uuid.UUID) error
	LeaveFleet(ctx context.Context, driverUserID uuid.UUID) error
	AddVehicle(ctx context.Context, ownerID, vehicleID uuid.UUID) error
	GetDrivers(ctx context.Context, ownerID uuid.UUID) ([]*entity.DriverProfile, error)
	GetVehicles(ctx context.Context, ownerID uuid.UUID) ([]*entity.Vehicle, error)
	GetDriversWithLocation(ctx context.Context, ownerID uuid.UUID) ([]*DriverLocation, error)
	GetAllDriversWithLocation(ctx context.Context) ([]*DriverLocation, error)
	AddDriverByCode(ctx context.Context, ownerID uuid.UUID, code string) error
	FindDriverByCode(ctx context.Context, code string) (*entity.DriverProfile, error)
	GetDashboard(ctx context.Context, ownerID uuid.UUID, orderRepo repository.OrderRepository) (*DashboardStats, error)
}

type DriverLocation struct {
	Driver   *entity.DriverProfile
	Location *entity.LocationSnapshot
}

type fleetUseCase struct {
	fleetRepo  repository.FleetRepository
	driverRepo repository.DriverRepository
	geoRepo    repository.GeoRepository
	userRepo   repository.UserRepository
}

func New(
	fleetRepo repository.FleetRepository,
	driverRepo repository.DriverRepository,
	geoRepo repository.GeoRepository,
	userRepo repository.UserRepository,
) UseCase {
	return &fleetUseCase{
		fleetRepo:  fleetRepo,
		driverRepo: driverRepo,
		geoRepo:    geoRepo,
		userRepo:   userRepo,
	}
}

func (uc *fleetUseCase) GetMyFleet(ctx context.Context, ownerID uuid.UUID) (*entity.Fleet, error) {
	return uc.fleetRepo.GetByOwnerID(ctx, ownerID)
}

func (uc *fleetUseCase) AddDriver(ctx context.Context, ownerID, driverID uuid.UUID) error {
	fleet, err := uc.fleetRepo.GetByOwnerID(ctx, ownerID)
	if err != nil {
		return domainerrors.ErrNotFound
	}
	member := &entity.FleetMember{
		ID:       uuid.New(),
		FleetID:  fleet.ID,
		DriverID: &driverID,
	}
	return uc.fleetRepo.AddDriver(ctx, member)
}

// RemoveDriver — владелец убирает водителя из своего автопарка.
func (uc *fleetUseCase) RemoveDriver(ctx context.Context, ownerID, driverID uuid.UUID) error {
	fleet, err := uc.fleetRepo.GetByOwnerID(ctx, ownerID)
	if err != nil {
		return domainerrors.ErrNotFound
	}
	return uc.fleetRepo.RemoveDriver(ctx, fleet.ID, driverID)
}

// LeaveFleet — водитель сам выходит из автопарка, в котором состоит.
func (uc *fleetUseCase) LeaveFleet(ctx context.Context, driverUserID uuid.UUID) error {
	profile, err := uc.driverRepo.GetByUserID(ctx, driverUserID)
	if err != nil {
		return domainerrors.ErrNotFound
	}
	if profile.FleetID == nil {
		return nil // не состоит в автопарке — ничего не делаем
	}
	return uc.fleetRepo.RemoveDriver(ctx, *profile.FleetID, profile.ID)
}

func (uc *fleetUseCase) AddVehicle(ctx context.Context, ownerID, vehicleID uuid.UUID) error {
	fleet, err := uc.fleetRepo.GetByOwnerID(ctx, ownerID)
	if err != nil {
		return domainerrors.ErrNotFound
	}
	member := &entity.FleetMember{
		ID:        uuid.New(),
		FleetID:   fleet.ID,
		VehicleID: &vehicleID,
	}
	return uc.fleetRepo.AddVehicle(ctx, member)
}

func (uc *fleetUseCase) GetDrivers(ctx context.Context, ownerID uuid.UUID) ([]*entity.DriverProfile, error) {
	fleet, err := uc.fleetRepo.GetByOwnerID(ctx, ownerID)
	if err != nil {
		return nil, err
	}
	return uc.fleetRepo.GetDrivers(ctx, fleet.ID)
}

func (uc *fleetUseCase) GetVehicles(ctx context.Context, ownerID uuid.UUID) ([]*entity.Vehicle, error) {
	fleet, err := uc.fleetRepo.GetByOwnerID(ctx, ownerID)
	if err != nil {
		return nil, err
	}
	return uc.fleetRepo.GetVehicles(ctx, fleet.ID)
}

// GetAllDriversWithLocation — все водители, кто недавно слал координаты (для админ-карты).
func (uc *fleetUseCase) GetAllDriversWithLocation(ctx context.Context) ([]*DriverLocation, error) {
	since := time.Now().Add(-15 * time.Minute)
	snaps, err := uc.geoRepo.GetAllRecentLocations(ctx, since)
	if err != nil {
		return nil, err
	}
	ids := make([]uuid.UUID, 0, len(snaps))
	for _, s := range snaps {
		ids = append(ids, s.DriverID)
	}
	drivers, _ := uc.driverRepo.GetByIDs(ctx, ids)
	result := make([]*DriverLocation, 0, len(snaps))
	for _, s := range snaps {
		d := drivers[s.DriverID]
		if d == nil {
			continue
		}
		snap := s
		result = append(result, &DriverLocation{Driver: d, Location: snap})
	}
	return result, nil
}

func (uc *fleetUseCase) GetDriversWithLocation(ctx context.Context, ownerID uuid.UUID) ([]*DriverLocation, error) {
	fleet, err := uc.fleetRepo.GetByOwnerID(ctx, ownerID)
	if err != nil {
		return nil, err
	}
	drivers, err := uc.fleetRepo.GetDrivers(ctx, fleet.ID)
	if err != nil {
		return nil, err
	}
	result := make([]*DriverLocation, 0, len(drivers))
	for _, d := range drivers {
		dl := &DriverLocation{Driver: d}
		loc, err := uc.geoRepo.GetLatestByDriverID(ctx, d.ID)
		if err == nil {
			dl.Location = loc
		}
		result = append(result, dl)
	}
	return result, nil
}

func (uc *fleetUseCase) AddDriverByCode(ctx context.Context, ownerID uuid.UUID, code string) error {
	user, err := uc.userRepo.GetByInviteCode(ctx, code)
	if err != nil {
		return domainerrors.ErrNotFound
	}
	driver, err := uc.driverRepo.GetByUserID(ctx, user.ID)
	if err != nil {
		return domainerrors.ErrNotFound
	}
	return uc.AddDriver(ctx, ownerID, driver.ID)
}

func (uc *fleetUseCase) FindDriverByCode(ctx context.Context, code string) (*entity.DriverProfile, error) {
	user, err := uc.userRepo.GetByInviteCode(ctx, code)
	if err != nil {
		return nil, domainerrors.ErrNotFound
	}
	return uc.driverRepo.GetByUserID(ctx, user.ID)
}
