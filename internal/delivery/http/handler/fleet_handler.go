package handler

import (
	"github.com/gin-gonic/gin"
	"github.com/truck-delivery/platform/internal/delivery/http/dto"
	"github.com/truck-delivery/platform/internal/delivery/http/middleware"
	"github.com/truck-delivery/platform/internal/domain/repository"
	fleetUC "github.com/truck-delivery/platform/internal/usecase/fleet"
)

type FleetHandler struct {
	uc         fleetUC.UseCase
	driverRepo repository.DriverRepository
<<<<<<< HEAD
	orderRepo  repository.OrderRepository
=======
>>>>>>> d63406f9289b56fc77dbdd6f90c642f1693b1f4c
}

func NewFleetHandler(uc fleetUC.UseCase) *FleetHandler {
	return &FleetHandler{uc: uc}
}

<<<<<<< HEAD
// NewFleetHandlerWithOrders — конструктор с orderRepo для дашборда.
func NewFleetHandlerWithOrders(uc fleetUC.UseCase, orderRepo repository.OrderRepository) *FleetHandler {
	return &FleetHandler{uc: uc, orderRepo: orderRepo}
}

// GetDashboard godoc
// @Summary      Дашборд автопарка
// @Description  Агрегаты: траки, водители, в рейсе, свободны, рейсы за месяц
// @Tags         fleet
// @Produce      json
// @Success      200 {object} map[string]interface{}
// @Router       /fleet/dashboard [get]
func (h *FleetHandler) GetDashboard(c *gin.Context) {
	ownerID := middleware.MustUserID(c)
	stats, err := h.uc.GetDashboard(c.Request.Context(), ownerID, h.orderRepo)
	if err != nil { dto.Internal(c, err); return }
	dto.OK(c, stats)
}

=======
>>>>>>> d63406f9289b56fc77dbdd6f90c642f1693b1f4c
func (h *FleetHandler) GetMyFleet(c *gin.Context) {
	ownerID := middleware.MustUserID(c)
	fleet, err := h.uc.GetMyFleet(c.Request.Context(), ownerID)
	if err != nil { dto.Internal(c, err); return }
	dto.OK(c, fleet)
}

func (h *FleetHandler) GetDrivers(c *gin.Context) {
	ownerID := middleware.MustUserID(c)
	drivers, err := h.uc.GetDrivers(c.Request.Context(), ownerID)
	if err != nil { dto.Internal(c, err); return }
	dto.OK(c, drivers)
}

func (h *FleetHandler) GetVehicles(c *gin.Context) {
	ownerID := middleware.MustUserID(c)
	vehicles, err := h.uc.GetVehicles(c.Request.Context(), ownerID)
	if err != nil { dto.Internal(c, err); return }
	dto.OK(c, vehicles)
}

func (h *FleetHandler) GetMap(c *gin.Context) {
	ownerID := middleware.MustUserID(c)
	locations, err := h.uc.GetDriversWithLocation(c.Request.Context(), ownerID)
	if err != nil { dto.Internal(c, err); return }
	dto.OK(c, locations)
}

func (h *FleetHandler) AddDriver(c *gin.Context) {
	var req struct {
		InviteCode string `json:"invite_code" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil { dto.BadRequest(c, err.Error()); return }
	ownerID := middleware.MustUserID(c)
	if err := h.uc.AddDriverByCode(c.Request.Context(), ownerID, req.InviteCode); err != nil {
		dto.Internal(c, err); return
	}
	dto.OK(c, gin.H{"message": "driver added"})
}

func (h *FleetHandler) AddVehicle(c *gin.Context) {
	dto.OK(c, gin.H{"message": "ok"})
}

func (h *FleetHandler) FindDriverByCode(c *gin.Context) {
	code := c.Param("code")
	driver, err := h.uc.FindDriverByCode(c.Request.Context(), code)
	if err != nil { dto.NotFound(c); return }
	dto.OK(c, driver)
<<<<<<< HEAD
}
=======
}
>>>>>>> d63406f9289b56fc77dbdd6f90c642f1693b1f4c
