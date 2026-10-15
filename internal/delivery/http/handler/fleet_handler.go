package handler

import (
	"context"
	notifUC "github.com/truck-delivery/platform/internal/usecase/notification"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/truck-delivery/platform/internal/delivery/http/dto"
	"github.com/truck-delivery/platform/internal/delivery/http/middleware"
	"github.com/truck-delivery/platform/internal/domain/entity"
	"github.com/truck-delivery/platform/internal/domain/repository"
	fleetUC "github.com/truck-delivery/platform/internal/usecase/fleet"
)

type FleetHandler struct {
	uc          fleetUC.UseCase
	orderRepo   repository.OrderRepository
	userRepo    repository.UserRepository
	driverRepo  repository.DriverRepository
	vehicleRepo repository.VehicleRepository
	ratingRepo  repository.RatingRepository
	notifUC     *notifUC.UseCase
}

func NewFleetHandler(uc fleetUC.UseCase) *FleetHandler {
	return &FleetHandler{uc: uc}
}

// NewFleetHandlerFull — полный конструктор с репозиториями для обогащения DTO.
func NewFleetHandlerFull(
	uc fleetUC.UseCase,
	orderRepo repository.OrderRepository,
	userRepo repository.UserRepository,
	driverRepo repository.DriverRepository,
	vehicleRepo repository.VehicleRepository,
	ratingRepo repository.RatingRepository,
	notif *notifUC.UseCase,
) *FleetHandler {
	return &FleetHandler{
		uc:          uc,
		orderRepo:   orderRepo,
		userRepo:    userRepo,
		driverRepo:  driverRepo,
		vehicleRepo: vehicleRepo,
		ratingRepo:  ratingRepo,
		notifUC:     notif,
	}
}

// ---------- DTO ----------

type fleetDTO struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	IsActive    bool   `json:"is_active"`
	InviteCode  string `json:"invite_code"`
}

type fleetVehicleDTO struct {
	ID                string   `json:"id"`
	PlateNumber       string   `json:"plate_number"`
	Model             string   `json:"model"`
	Type              string   `json:"type"`
	CapacityKg        float64  `json:"capacity_kg"`
	VolumeM3          float64  `json:"volume_m3"`
	IsAvailable       bool     `json:"is_available"`
	HasDriver         bool     `json:"has_driver"`
	DriverName        string   `json:"driver_name"`
	DriverPhone       string   `json:"driver_phone"`
	ActiveOrderNumber string   `json:"active_order_number"`
	ActiveOrderTo     string   `json:"active_order_to"`
	ActiveOrderStatus string   `json:"active_order_status"`
	ActiveOrderFrom   string   `json:"active_order_from"`
	ActiveOrderRoute  []string `json:"active_order_route"`
}

type fleetDriverDTO struct {
	ID                string   `json:"id"`
	FullName          string   `json:"full_name"`
	Phone             string   `json:"phone"`
	Status            string   `json:"status"`
	AvgRating         float64  `json:"avg_rating"`
	TotalRatings      int      `json:"total_ratings"`
	VehicleModel      string   `json:"vehicle_model"`
	PlateNumber       string   `json:"plate_number"`
	ActiveOrderNumber string   `json:"active_order_number"`
	ActiveOrderTo     string   `json:"active_order_to"`
	ActiveOrderStatus string   `json:"active_order_status"`
	ActiveOrderFrom   string   `json:"active_order_from"`
	ActiveOrderRoute  []string `json:"active_order_route"`
}

type fleetMapPointDTO struct {
	DriverID     string  `json:"driver_id"`
	FullName     string  `json:"full_name"`
	Phone        string  `json:"phone"`
	Lat          float64 `json:"lat"`
	Lng          float64 `json:"lng"`
	HasOrder     bool    `json:"has_order"`
	PlateNumber  string  `json:"plate_number"`
	VehicleModel string  `json:"vehicle_model"`
	VehicleType  string  `json:"vehicle_type"`
	IsAvailable  bool    `json:"is_available"`
	// Свежесть точки: когда водитель последний раз прислал координаты.
	UpdatedAt    string `json:"updated_at"`
	StaleSeconds int    `json:"stale_seconds"`
}

// ---------- Handlers ----------

func (h *FleetHandler) GetDashboard(c *gin.Context) {
	ownerID := middleware.MustUserID(c)
	stats, err := h.uc.GetDashboard(c.Request.Context(), ownerID, h.orderRepo)
	if err != nil {
		dto.Internal(c, err)
		return
	}
	dto.OK(c, stats)
}

func (h *FleetHandler) GetMyFleet(c *gin.Context) {
	ownerID := middleware.MustUserID(c)
	fleet, err := h.uc.GetMyFleet(c.Request.Context(), ownerID)
	if err != nil {
		dto.Internal(c, err)
		return
	}

	out := fleetDTO{
		ID:          fleet.ID.String(),
		Name:        fleet.Name,
		Description: fleet.Description,
		IsActive:    fleet.IsActive,
	}
	if owner, oerr := h.userRepo.GetByID(c.Request.Context(), ownerID); oerr == nil && owner != nil {
		out.InviteCode = owner.InviteCode
	}
	dto.OK(c, out)
}

func (h *FleetHandler) GetDrivers(c *gin.Context) {
	ownerID := middleware.MustUserID(c)
	drivers, err := h.uc.GetDrivers(c.Request.Context(), ownerID)
	if err != nil {
		dto.Internal(c, err)
		return
	}

	ctx := c.Request.Context()

	// Батч-загрузка связанных данных: по одному запросу на сущность вместо N.
	driverIDs := make([]uuid.UUID, 0, len(drivers))
	userIDs := make([]uuid.UUID, 0, len(drivers))
	for _, d := range drivers {
		driverIDs = append(driverIDs, d.ID)
		userIDs = append(userIDs, d.UserID)
	}
	users, _ := h.userRepo.GetByIDs(ctx, userIDs)
	ratings, _ := h.ratingRepo.GetSummariesByDriverIDs(ctx, driverIDs)
	vehicles, _ := h.vehicleRepo.GetByDriverIDs(ctx, driverIDs)
	active, _ := h.orderRepo.ActiveByDriverIDs(ctx, driverIDs)

	out := make([]fleetDriverDTO, 0, len(drivers))
	for _, d := range drivers {
		item := fleetDriverDTO{
			ID:     d.ID.String(),
			Status: string(d.Status),
		}
		if u := users[d.UserID]; u != nil {
			item.FullName = u.FullName
			item.Phone = u.Phone
		}
		if sum := ratings[d.ID]; sum != nil {
			item.AvgRating = sum.Average
			item.TotalRatings = sum.TotalRatings
		}
		if vs := vehicles[d.ID]; len(vs) > 0 {
			item.VehicleModel = vs[0].Model
			item.PlateNumber = vs[0].PlateNumber
		}
		if o := active[d.ID]; o != nil {
			item.ActiveOrderNumber = o.OrderNumber
			item.ActiveOrderTo = orderTo(o)
			item.ActiveOrderStatus = string(o.Status)
			item.ActiveOrderFrom = orderFrom(o)
			item.ActiveOrderRoute = orderRoute(o)
		}
		out = append(out, item)
	}
	dto.OK(c, out)
}

func (h *FleetHandler) GetVehicles(c *gin.Context) {
	ownerID := middleware.MustUserID(c)
	vehicles, err := h.uc.GetVehicles(c.Request.Context(), ownerID)
	if err != nil {
		dto.Internal(c, err)
		return
	}

	ctx := c.Request.Context()

	// Батч-загрузка: профили водителей, их пользователи и активные заявки —
	// по одному запросу на сущность вместо нескольких на каждую машину.
	driverIDs := make([]uuid.UUID, 0, len(vehicles))
	for _, v := range vehicles {
		if v.DriverID != nil {
			driverIDs = append(driverIDs, *v.DriverID)
		}
	}
	profiles, _ := h.driverRepo.GetByIDs(ctx, driverIDs)
	userIDs := make([]uuid.UUID, 0, len(profiles))
	for _, p := range profiles {
		userIDs = append(userIDs, p.UserID)
	}
	users, _ := h.userRepo.GetByIDs(ctx, userIDs)
	active, _ := h.orderRepo.ActiveByDriverIDs(ctx, driverIDs)

	out := make([]fleetVehicleDTO, 0, len(vehicles))
	for _, v := range vehicles {
		item := fleetVehicleDTO{
			ID:          v.ID.String(),
			PlateNumber: v.PlateNumber,
			Model:       v.Model,
			Type:        string(v.Type),
			CapacityKg:  v.CapacityKg,
			VolumeM3:    v.VolumeM3,
			IsAvailable: v.IsAvailable,
			HasDriver:   v.DriverID != nil,
		}
		if v.DriverID != nil {
			if p := profiles[*v.DriverID]; p != nil {
				if u := users[p.UserID]; u != nil {
					item.DriverName = u.FullName
					item.DriverPhone = u.Phone
				}
			}
			if o := active[*v.DriverID]; o != nil {
				item.ActiveOrderNumber = o.OrderNumber
				item.ActiveOrderTo = orderTo(o)
				item.ActiveOrderStatus = string(o.Status)
				item.ActiveOrderFrom = orderFrom(o)
				item.ActiveOrderRoute = orderRoute(o)
			}
		}
		out = append(out, item)
	}
	dto.OK(c, out)
}

// AdminMap — все траки системы (для админа/диспетчера).
func (h *FleetHandler) AdminMap(c *gin.Context) {
	ctx := c.Request.Context()
	locations, err := h.uc.GetAllDriversWithLocation(ctx)
	if err != nil {
		dto.Internal(c, err)
		return
	}
	driverIDs := make([]uuid.UUID, 0, len(locations))
	userIDs := make([]uuid.UUID, 0, len(locations))
	for _, loc := range locations {
		if loc.Driver == nil {
			continue
		}
		driverIDs = append(driverIDs, loc.Driver.ID)
		userIDs = append(userIDs, loc.Driver.UserID)
	}
	users, _ := h.userRepo.GetByIDs(ctx, userIDs)
	vehicles, _ := h.vehicleRepo.GetByDriverIDs(ctx, driverIDs)
	out := make([]fleetMapPointDTO, 0, len(locations))
	for _, loc := range locations {
		if loc.Driver == nil || loc.Location == nil {
			continue
		}
		point := fleetMapPointDTO{
			DriverID: loc.Driver.ID.String(),
			Lat:      loc.Location.Lat,
			Lng:      loc.Location.Lng,
			HasOrder: loc.Location.OrderID != nil,
		}
		if !loc.Location.CreatedAt.IsZero() {
			point.UpdatedAt = loc.Location.CreatedAt.UTC().Format(time.RFC3339)
			point.StaleSeconds = int(time.Since(loc.Location.CreatedAt).Seconds())
			if point.StaleSeconds < 0 {
				point.StaleSeconds = 0
			}
		}
		if u := users[loc.Driver.UserID]; u != nil {
			point.FullName = u.FullName
			point.Phone = u.Phone
		}
		if vs := vehicles[loc.Driver.ID]; len(vs) > 0 {
			point.VehicleModel = vs[0].Model
			point.PlateNumber = vs[0].PlateNumber
			point.VehicleType = string(vs[0].Type)
		}
		out = append(out, point)
	}
	dto.OK(c, gin.H{"points": out})
}

func (h *FleetHandler) GetMap(c *gin.Context) {
	ownerID := middleware.MustUserID(c)
	locations, err := h.uc.GetDriversWithLocation(c.Request.Context(), ownerID)
	if err != nil {
		dto.Internal(c, err)
		return
	}

	ctx := c.Request.Context()

	// Батч-загрузка пользователей и машин одним запросом вместо запроса на точку.
	driverIDs := make([]uuid.UUID, 0, len(locations))
	userIDs := make([]uuid.UUID, 0, len(locations))
	for _, loc := range locations {
		if loc.Driver == nil {
			continue
		}
		driverIDs = append(driverIDs, loc.Driver.ID)
		userIDs = append(userIDs, loc.Driver.UserID)
	}
	users, _ := h.userRepo.GetByIDs(ctx, userIDs)
	vehicles, _ := h.vehicleRepo.GetByDriverIDs(ctx, driverIDs)

	out := make([]fleetMapPointDTO, 0, len(locations))
	for _, loc := range locations {
		if loc.Driver == nil || loc.Location == nil {
			continue
		}
		point := fleetMapPointDTO{
			DriverID: loc.Driver.ID.String(),
			Lat:      loc.Location.Lat,
			Lng:      loc.Location.Lng,
			HasOrder: loc.Location.OrderID != nil,
		}
		if !loc.Location.CreatedAt.IsZero() {
			point.UpdatedAt = loc.Location.CreatedAt.UTC().Format(time.RFC3339)
			point.StaleSeconds = int(time.Since(loc.Location.CreatedAt).Seconds())
			if point.StaleSeconds < 0 {
				point.StaleSeconds = 0
			}
		}
		if u := users[loc.Driver.UserID]; u != nil {
			point.FullName = u.FullName
			point.Phone = u.Phone
		}
		if vs := vehicles[loc.Driver.ID]; len(vs) > 0 {
			point.PlateNumber = vs[0].PlateNumber
			point.VehicleModel = vs[0].Model
			point.VehicleType = string(vs[0].Type)
			point.IsAvailable = vs[0].IsAvailable
		}
		out = append(out, point)
	}
	dto.OK(c, out)
}

func (h *FleetHandler) AddDriver(c *gin.Context) {
	var req struct {
		InviteCode string `json:"invite_code" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		dto.BadRequest(c, err.Error())
		return
	}
	ownerID := middleware.MustUserID(c)
	if err := h.uc.AddDriverByCode(c.Request.Context(), ownerID, req.InviteCode); err != nil {
		dto.Internal(c, err)
		return
	}
	dto.OK(c, gin.H{"message": "driver added"})
}

// LookupVehicle — поиск машины по номеру (перед добавлением владельцем).
// GET /fleet/vehicles/lookup?plate=XXX
// Возвращает {found:true, vehicle:{...}} если машина есть, иначе {found:false}.
func (h *FleetHandler) LookupVehicle(c *gin.Context) {
	plate := c.Query("plate")
	if plate == "" {
		dto.BadRequest(c, "plate is required")
		return
	}
	v, err := h.uc.LookupVehicleByPlate(c.Request.Context(), plate)
	if err != nil {
		dto.Internal(c, err)
		return
	}
	if v == nil {
		dto.OK(c, gin.H{"found": false})
		return
	}
	driverName := ""
	if v.DriverID != nil {
		if p, e := h.driverRepo.GetByID(c.Request.Context(), *v.DriverID); e == nil {
			if u, e2 := h.userRepo.GetByID(c.Request.Context(), p.UserID); e2 == nil {
				driverName = u.FullName
			}
		}
	}
	dto.OK(c, gin.H{"found": true, "vehicle": gin.H{
		"plate_number": v.PlateNumber,
		"model":        v.Model,
		"type":         string(v.Type),
		"capacity_kg":  v.CapacityKg,
		"volume_m3":    v.VolumeM3,
		"has_driver":   v.DriverID != nil,
		"driver_name":  driverName,
	}})
}

// AddFleetVehicle — владелец добавляет машину по номеру.
// POST /fleet/vehicles  body: { plate_number, [model, type, capacity_kg, volume_m3] }
// Если машина уже есть — данные и водитель подтягиваются автоматически.
// Если нет — обязательны model/type/capacity_kg/volume_m3 (владелец вводит вручную).
func (h *FleetHandler) AddFleetVehicle(c *gin.Context) {
	var req struct {
		PlateNumber string  `json:"plate_number" binding:"required"`
		Model       string  `json:"model"`
		Type        string  `json:"type"`
		CapacityKg  float64 `json:"capacity_kg"`
		VolumeM3    float64 `json:"volume_m3"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		dto.BadRequest(c, err.Error())
		return
	}
	ownerID := middleware.MustUserID(c)

	// есть ли уже такая машина
	existing, err := h.uc.LookupVehicleByPlate(c.Request.Context(), req.PlateNumber)
	if err != nil {
		dto.Internal(c, err)
		return
	}

	var details *fleetUC.VehicleDetails
	if existing == nil {
		// машины нет — нужны данные от владельца
		if req.Type == "" || req.CapacityKg <= 0 || req.VolumeM3 <= 0 {
			// сигнализируем клиенту, что нужны доп. данные
			c.JSON(http.StatusOK, gin.H{"data": gin.H{"need_details": true}})
			return
		}
		details = &fleetUC.VehicleDetails{
			Model:      req.Model,
			Type:       req.Type,
			CapacityKg: req.CapacityKg,
			VolumeM3:   req.VolumeM3,
		}
	}

	v, err := h.uc.AddFleetVehicleByPlate(c.Request.Context(), ownerID, req.PlateNumber, details)
	if err != nil {
		dto.Internal(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"data": gin.H{
		"id":           v.ID.String(),
		"plate_number": v.PlateNumber,
		"model":        v.Model,
		"type":         string(v.Type),
		"capacity_kg":  v.CapacityKg,
		"volume_m3":    v.VolumeM3,
		"has_driver":   v.DriverID != nil,
	}})
}

// ReassignVehicle — владелец меняет водителя у машины парка.
// PATCH /fleet/vehicles/:id/driver  body: { driver_id }
func (h *FleetHandler) ReassignVehicle(c *gin.Context) {
	vehicleID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		dto.BadRequest(c, "invalid vehicle id")
		return
	}
	var req struct {
		DriverID string `json:"driver_id" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		dto.BadRequest(c, err.Error())
		return
	}
	driverID, err := uuid.Parse(req.DriverID)
	if err != nil {
		dto.BadRequest(c, "invalid driver id")
		return
	}
	ownerID := middleware.MustUserID(c)
	if err := h.uc.ReassignVehicle(c.Request.Context(), ownerID, vehicleID, driverID); err != nil {
		dto.Internal(c, err)
		return
	}
	dto.OK(c, gin.H{"message": "vehicle reassigned"})
}

// RemoveVehicle — владелец удаляет машину из парка.
// DELETE /fleet/vehicles/:id
func (h *FleetHandler) RemoveVehicle(c *gin.Context) {
	vehicleID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		dto.BadRequest(c, "invalid vehicle id")
		return
	}
	ownerID := middleware.MustUserID(c)
	if err := h.uc.RemoveVehicle(c.Request.Context(), ownerID, vehicleID); err != nil {
		dto.Internal(c, err)
		return
	}
	dto.OK(c, gin.H{"message": "vehicle removed"})
}

// GetMyVehicles — транспорт текущего водителя (для экрана «Мой трак»).
func (h *FleetHandler) GetMyVehicles(c *gin.Context) {
	profile, err := h.driverRepo.GetByUserID(c.Request.Context(), middleware.MustUserID(c))
	if err != nil {
		dto.NotFound(c)
		return
	}
	vehicles, err := h.vehicleRepo.GetByDriverID(c.Request.Context(), profile.ID)
	if err != nil {
		dto.Internal(c, err)
		return
	}
	out := make([]gin.H, 0, len(vehicles))
	for _, v := range vehicles {
		out = append(out, gin.H{
			"id":           v.ID.String(),
			"plate_number": v.PlateNumber,
			"model":        v.Model,
			"type":         string(v.Type),
			"capacity_kg":  v.CapacityKg,
			"volume_m3":    v.VolumeM3,
			"is_available": v.IsAvailable,
		})
	}
	dto.OK(c, out)
}

// AddVehicle — водитель регистрирует свой транспорт. ТС в схеме привязано к
// driver_profiles (driver_id NOT NULL), поэтому добавляет именно водитель.
func (h *FleetHandler) AddVehicle(c *gin.Context) {
	role := middleware.MustRole(c)
	if role != entity.RoleDriver {
		dto.Fail(c, http.StatusBadRequest, "vehicle must be registered by its driver")
		return
	}
	var req struct {
		PlateNumber string  `json:"plate_number" binding:"required"`
		Model       string  `json:"model"`
		Type        string  `json:"type"        binding:"required"`
		CapacityKg  float64 `json:"capacity_kg" binding:"required,gt=0"`
		VolumeM3    float64 `json:"volume_m3"   binding:"required,gt=0"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		dto.BadRequest(c, err.Error())
		return
	}
	if vt := entity.VehicleType(req.Type); !vt.Valid() {
		dto.BadRequest(c, "неизвестный тип кузова: "+req.Type)
		return
	}
	userID := middleware.MustUserID(c)
	profile, err := h.driverRepo.GetByUserID(c.Request.Context(), userID)
	if err != nil {
		dto.NotFound(c)
		return
	}

	// Если машина с таким номером уже есть (владелец добавил её без водителя) —
	// привязываем водителя к ней, а не создаём дубль. Данные водителя имеют
	// приоритет (он «хозяин» машины), но fleet_id сохраняется.
	if existing, e := h.vehicleRepo.GetByPlate(c.Request.Context(), req.PlateNumber); e == nil && existing != nil {
		if existing.DriverID != nil && *existing.DriverID != profile.ID {
			dto.Fail(c, http.StatusConflict, "vehicle with this plate already belongs to another driver")
			return
		}
		did := profile.ID
		existing.DriverID = &did
		existing.Model = req.Model
		existing.Type = entity.VehicleType(req.Type)
		existing.CapacityKg = req.CapacityKg
		existing.VolumeM3 = req.VolumeM3
		if err := h.vehicleRepo.Update(c.Request.Context(), existing); err != nil {
			dto.Internal(c, err)
			return
		}
		c.JSON(http.StatusCreated, gin.H{"data": gin.H{
			"id":           existing.ID.String(),
			"plate_number": existing.PlateNumber,
			"model":        existing.Model,
			"type":         string(existing.Type),
			"capacity_kg":  existing.CapacityKg,
			"volume_m3":    existing.VolumeM3,
		}})
		return
	}

	v := entity.NewVehicle(profile.ID, req.PlateNumber, req.Model, entity.VehicleType(req.Type), req.CapacityKg, req.VolumeM3)
	if err := h.vehicleRepo.Create(c.Request.Context(), v); err != nil {
		dto.Internal(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"data": gin.H{
		"id":           v.ID.String(),
		"plate_number": v.PlateNumber,
		"model":        v.Model,
		"type":         string(v.Type),
		"capacity_kg":  v.CapacityKg,
		"volume_m3":    v.VolumeM3,
	}})
}

// UpdateVehicle — водитель редактирует данные своего трака (например, сменил машину).
// PATCH /vehicles/:id  body: { plate_number, model, type, capacity_kg, volume_m3 }
func (h *FleetHandler) UpdateVehicle(c *gin.Context) {
	role := middleware.MustRole(c)
	if role != entity.RoleDriver {
		dto.Fail(c, http.StatusBadRequest, "vehicle can be edited only by its driver")
		return
	}
	vehicleID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		dto.BadRequest(c, "invalid vehicle id")
		return
	}
	var req struct {
		PlateNumber string  `json:"plate_number" binding:"required"`
		Model       string  `json:"model"`
		Type        string  `json:"type"        binding:"required"`
		CapacityKg  float64 `json:"capacity_kg" binding:"required,gt=0"`
		VolumeM3    float64 `json:"volume_m3"   binding:"required,gt=0"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		dto.BadRequest(c, err.Error())
		return
	}
	userID := middleware.MustUserID(c)
	profile, err := h.driverRepo.GetByUserID(c.Request.Context(), userID)
	if err != nil {
		dto.NotFound(c)
		return
	}
	if vt := entity.VehicleType(req.Type); !vt.Valid() {
		dto.BadRequest(c, "неизвестный тип кузова: "+req.Type)
		return
	}
	v, err := h.vehicleRepo.GetByID(c.Request.Context(), vehicleID)
	if err != nil {
		dto.NotFound(c)
		return
	}
	if v.DriverID == nil || *v.DriverID != profile.ID {
		dto.Fail(c, http.StatusForbidden, "vehicle does not belong to you")
		return
	}
	v.PlateNumber = req.PlateNumber
	v.Model = req.Model
	v.Type = entity.VehicleType(req.Type)
	v.CapacityKg = req.CapacityKg
	v.VolumeM3 = req.VolumeM3
	if err := h.vehicleRepo.Update(c.Request.Context(), v); err != nil {
		dto.Internal(c, err)
		return
	}
	dto.OK(c, gin.H{
		"id":           v.ID.String(),
		"plate_number": v.PlateNumber,
		"model":        v.Model,
		"type":         string(v.Type),
		"capacity_kg":  v.CapacityKg,
		"volume_m3":    v.VolumeM3,
		"is_available": v.IsAvailable,
	})
}

func (h *FleetHandler) FindDriverByCode(c *gin.Context) {
	code := c.Param("code")
	driver, err := h.uc.FindDriverByCode(c.Request.Context(), code)
	if err != nil {
		dto.NotFound(c)
		return
	}
	dto.OK(c, driver)
}

// AssignOrder — владелец парка назначает доступную заявку своему водителю.
// POST /fleet/orders/:id/assign  body: { "driver_id": "<profile-uuid>" }
func (h *FleetHandler) AssignOrder(c *gin.Context) {
	ownerID := middleware.MustUserID(c)
	orderID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		dto.BadRequest(c, "invalid order id")
		return
	}
	var req struct {
		DriverID string `json:"driver_id" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		dto.BadRequest(c, err.Error())
		return
	}
	driverProfileID, err := uuid.Parse(req.DriverID)
	if err != nil {
		dto.BadRequest(c, "invalid driver id")
		return
	}

	// Водитель должен принадлежать парку этого владельца.
	drivers, err := h.uc.GetDrivers(c.Request.Context(), ownerID)
	if err != nil {
		dto.Internal(c, err)
		return
	}
	inFleet := false
	for _, d := range drivers {
		if d.ID == driverProfileID {
			inFleet = true
			break
		}
	}
	if !inFleet {
		dto.Fail(c, http.StatusForbidden, "driver is not in your fleet")
		return
	}

	order, err := h.orderRepo.GetByID(c.Request.Context(), orderID)
	if err != nil {
		dto.NotFound(c)
		return
	}
	if order.Status != entity.OrderStatusSearching {
		dto.Fail(c, http.StatusConflict, "order is no longer available")
		return
	}

	// Догруз: назначить вторую заявку можно, только если она в ту же сторону,
	// что и все уже активные у водителя.
	active, aerr := h.orderRepo.ActiveOrdersByDriverID(c.Request.Context(), driverProfileID)
	if aerr == nil {
		for _, a := range active {
			if !entity.OrdersSameDirection(a, order) {
				dto.Fail(c, http.StatusConflict,
					"driver already goes another direction: "+a.OrderNumber)
				return
			}
		}
	}

	prev := order.Status
	order.AssignedDriverID = &driverProfileID
	order.Status = entity.OrderStatusDriverPicked
	if err := h.orderRepo.Update(c.Request.Context(), order); err != nil {
		dto.Internal(c, err)
		return
	}

	// Помечаем водителя занятым, чтобы он не появлялся в поиске.
	if profile, perr := h.driverRepo.GetByID(c.Request.Context(), driverProfileID); perr == nil && profile != nil {
		profile.SetBusy()
		_ = h.driverRepo.Update(c.Request.Context(), profile)
		// Уведомляем водителя о назначенной заявке.
		if h.notifUC != nil {
			go h.notifUC.NotifyUser(context.Background(), profile.UserID,
				"Вам назначена заявка 📋", "Владелец автопарка назначил вам заявку № "+order.OrderNumber,
				map[string]string{"order_id": order.ID.String(), "type": "order_assigned"})
		}
	}

	_ = h.orderRepo.LogStatusChange(c.Request.Context(), order.ID, prev, entity.OrderStatusDriverPicked)
	dto.OK(c, gin.H{"message": "order assigned"})
}

// RemoveDriver — владелец убирает водителя из автопарка.
// DELETE /fleet/drivers/:id
func (h *FleetHandler) RemoveDriver(c *gin.Context) {
	ownerID := middleware.MustUserID(c)
	driverID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		dto.BadRequest(c, "invalid driver id")
		return
	}
	if err := h.uc.RemoveDriver(c.Request.Context(), ownerID, driverID); err != nil {
		dto.Internal(c, err)
		return
	}
	dto.OK(c, gin.H{"message": "driver removed"})
}

// LeaveFleet — водитель сам выходит из автопарка.
// DELETE /drivers/me/fleet
func (h *FleetHandler) LeaveFleet(c *gin.Context) {
	userID := middleware.MustUserID(c)
	if err := h.uc.LeaveFleet(c.Request.Context(), userID); err != nil {
		dto.Internal(c, err)
		return
	}
	dto.OK(c, gin.H{"message": "left fleet"})
}

// activeOrderForDriver — текущая заявка водителя (в работе или назначенная),
// nil если водитель свободен. Сначала ищем «в пути», затем «назначена».
// orderTo — пункт назначения заявки для краткого показа.
func orderTo(o *entity.Order) string {
	if o.ToRegion != "" {
		return o.ToRegion
	}
	return o.ToCountry
}

// orderFrom — пункт отправления заявки.
func orderFrom(o *entity.Order) string {
	if o.FromRegion != "" {
		return o.FromRegion
	}
	return o.FromCountry
}

// orderRoute — полный маршрут заявки по точкам (область, иначе страна), по порядку.
func orderRoute(o *entity.Order) []string {
	if len(o.Waypoints) > 0 {
		pts := make([]string, 0, len(o.Waypoints))
		for _, w := range o.Waypoints {
			label := w.Region
			if label == "" {
				label = w.Country
			}
			if label != "" {
				pts = append(pts, label)
			}
		}
		if len(pts) > 0 {
			return pts
		}
	}
	out := make([]string, 0, 2)
	if f := orderFrom(o); f != "" {
		out = append(out, f)
	}
	if t := orderTo(o); t != "" {
		out = append(out, t)
	}
	return out
}
