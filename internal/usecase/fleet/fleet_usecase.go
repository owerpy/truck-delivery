package fleet

import (
	"context"

	"github.com/google/uuid"
	domainerrors "github.com/truck-delivery/platform/internal/domain/errors"
	"github.com/truck-delivery/platform/internal/domain/entity"
	"github.com/truck-delivery/platform/internal/domain/repository"
)

type UseCase interface {
	GetMyFleet(ctx context.Context, ownerID uuid.UUID) (*entity.Fleet, error)
	AddDriver(ctx context.Context, ownerID, driverID uuid.UUID) error
	AddVehicle(ctx context.Context, ownerID, vehicleID uuid.UUID) error
	GetDrivers(ctx context.Context, ownerID uuid.UUID) ([]*entity.DriverProfile, error)
	GetVehicles(ctx context.Context, ownerID uuid.UUID) ([]*entity.Vehicle, error)
	GetDriversWithLocation(ctx context.Context, ownerID uuid.UUID) ([]*DriverLocation, error)
	AddDriverByCode(ctx context.Context, ownerID uuid.UUID, code string) error
	FindDriverByCode(ctx context.Context, code string) (*entity.DriverProfile, error)
<<<<<<< HEAD
	GetDashboard(ctx context.Context, ownerID uuid.UUID, orderRepo repository.OrderRepository) (*DashboardStats, error)
=======
>>>>>>> d63406f9289b56fc77dbdd6f90c642f1693b1f4c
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
	fleetRepo  repository.FleetRepository,
	driverRepo repository.DriverRepository,
	geoRepo    repository.GeoRepository,
	userRepo   repository.UserRepository,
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
		ID:      uuid.New(),
		FleetID: fleet.ID,
		DriverID: &driverID,
	}
	return uc.fleetRepo.AddDriver(ctx, member)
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
<<<<<<< HEAD
}
=======
}
>>>>>>> d63406f9289b56fc77dbdd6f90c642f1693b1f4c
