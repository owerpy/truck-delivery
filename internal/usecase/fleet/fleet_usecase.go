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
	// LookupVehicleByPlate — поиск машины по номеру: возвращает найденную машину
	// (с данными и водителем) либо nil, если такой ещё нет.
	LookupVehicleByPlate(ctx context.Context, plate string) (*entity.Vehicle, error)
	// AddFleetVehicleByPlate — владелец добавляет машину по номеру.
	// Если машина уже есть (зарегистрирована водителем) — она и её водитель
	// подтягиваются в парк. Если нет — создаётся машина без водителя по данным
	// от владельца (details). Возвращает итоговую машину.
	AddFleetVehicleByPlate(ctx context.Context, ownerID uuid.UUID, plate string, details *VehicleDetails) (*entity.Vehicle, error)
	// ReassignVehicle — сменить водителя у машины парка.
	ReassignVehicle(ctx context.Context, ownerID, vehicleID, newDriverID uuid.UUID) error
	// RemoveVehicle — владелец удаляет машину из парка. Если у машины есть
	// водитель — он тоже убирается из парка (машина и водитель связаны).
	RemoveVehicle(ctx context.Context, ownerID, vehicleID uuid.UUID) error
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
	fleetRepo   repository.FleetRepository
	driverRepo  repository.DriverRepository
	geoRepo     repository.GeoRepository
	userRepo    repository.UserRepository
	vehicleRepo repository.VehicleRepository
}

func New(
	fleetRepo repository.FleetRepository,
	driverRepo repository.DriverRepository,
	geoRepo repository.GeoRepository,
	userRepo repository.UserRepository,
	vehicleRepo repository.VehicleRepository,
) UseCase {
	return &fleetUseCase{
		fleetRepo:   fleetRepo,
		driverRepo:  driverRepo,
		geoRepo:     geoRepo,
		userRepo:    userRepo,
		vehicleRepo: vehicleRepo,
	}
}

// driverInFleet проверяет, что водитель — член парка этого владельца.
func (uc *fleetUseCase) driverInFleet(ctx context.Context, ownerID, driverID uuid.UUID) (*entity.Fleet, error) {
	fleet, err := uc.fleetRepo.GetByOwnerID(ctx, ownerID)
	if err != nil {
		return nil, domainerrors.ErrNotFound
	}
	drivers, err := uc.fleetRepo.GetDrivers(ctx, fleet.ID)
	if err != nil {
		return nil, err
	}
	for _, d := range drivers {
		if d.ID == driverID {
			return fleet, nil
		}
	}
	return nil, domainerrors.ErrForbidden
}

// VehicleDetails — данные машины, вводимые владельцем, когда машины ещё нет в базе.
type VehicleDetails struct {
	Model      string
	Type       string
	CapacityKg float64
	VolumeM3   float64
}

func (uc *fleetUseCase) LookupVehicleByPlate(ctx context.Context, plate string) (*entity.Vehicle, error) {
	v, err := uc.vehicleRepo.GetByPlate(ctx, plate)
	if err != nil {
		if err == domainerrors.ErrNotFound {
			return nil, nil // нет такой машины — не ошибка
		}
		return nil, err
	}
	return v, nil
}

func (uc *fleetUseCase) AddFleetVehicleByPlate(ctx context.Context, ownerID uuid.UUID, plate string, details *VehicleDetails) (*entity.Vehicle, error) {
	fleet, err := uc.fleetRepo.GetByOwnerID(ctx, ownerID)
	if err != nil {
		return nil, domainerrors.ErrNotFound
	}

	existing, err := uc.vehicleRepo.GetByPlate(ctx, plate)
	if err != nil && err != domainerrors.ErrNotFound {
		return nil, err
	}

	if existing != nil {
		// Машина уже есть (её зарегистрировал водитель). Привязываем к парку
		// и, если у неё есть водитель, добавляем его в парк — он появится в
		// разделе «Водители» автоматически.
		fleetID := fleet.ID
		existing.FleetID = &fleetID
		if err := uc.vehicleRepo.Update(ctx, existing); err != nil {
			return nil, err
		}
		if existing.DriverID != nil {
			// добавить водителя в парк (идемпотентно — AddDriver обновляет членство)
			_ = uc.AddDriver(ctx, ownerID, *existing.DriverID)
		}
		return existing, nil
	}

	// Машины нет — владелец добавляет по номеру с введёнными данными, без водителя.
	if details == nil {
		return nil, domainerrors.ErrNotFound // сигнал клиенту: нужны доп. данные
	}
	v := entity.NewFleetVehicle(fleet.ID, plate, details.Model,
		entity.VehicleType(details.Type), details.CapacityKg, details.VolumeM3)
	if err := uc.vehicleRepo.Create(ctx, v); err != nil {
		return nil, err
	}
	return v, nil
}

func (uc *fleetUseCase) ReassignVehicle(ctx context.Context, ownerID, vehicleID, newDriverID uuid.UUID) error {
	// новый водитель должен быть членом парка владельца
	if _, err := uc.driverInFleet(ctx, ownerID, newDriverID); err != nil {
		return err
	}
	v, err := uc.vehicleRepo.GetByID(ctx, vehicleID)
	if err != nil {
		return domainerrors.ErrNotFound
	}
	v.DriverID = &newDriverID
	return uc.vehicleRepo.Update(ctx, v)
}

func (uc *fleetUseCase) RemoveVehicle(ctx context.Context, ownerID, vehicleID uuid.UUID) error {
	fleet, err := uc.fleetRepo.GetByOwnerID(ctx, ownerID)
	if err != nil {
		return domainerrors.ErrNotFound
	}
	v, err := uc.vehicleRepo.GetByID(ctx, vehicleID)
	if err != nil {
		return domainerrors.ErrNotFound
	}
	// машина должна принадлежать этому парку
	if v.FleetID == nil || *v.FleetID != fleet.ID {
		return domainerrors.ErrForbidden
	}
	// если у машины есть водитель — убираем его из парка (машина и водитель связаны)
	if v.DriverID != nil {
		_ = uc.fleetRepo.RemoveDriver(ctx, fleet.ID, *v.DriverID)
	}
	// отвязываем машину от парка (сама машина остаётся у водителя, если он есть)
	v.FleetID = nil
	return uc.vehicleRepo.Update(ctx, v)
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
