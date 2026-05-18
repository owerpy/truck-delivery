package handler

import (
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/truck-delivery/platform/internal/delivery/http/dto"
	dispatcherUC "github.com/truck-delivery/platform/internal/usecase/dispatcher"
)

type DispatcherHandler struct{ uc dispatcherUC.UseCase }

func NewDispatcherHandler(uc dispatcherUC.UseCase) *DispatcherHandler {
	return &DispatcherHandler{uc: uc}
}

func (h *DispatcherHandler) GetPendingOrders(c *gin.Context) {
	orders, err := h.uc.GetPendingOrders(c.Request.Context())
	if err != nil { dto.Internal(c, err); return }
	dto.OK(c, orders)
}

func (h *DispatcherHandler) AssignDriver(c *gin.Context) {
	orderID, err := uuid.Parse(c.Param("id"))
	if err != nil { dto.BadRequest(c, "invalid order id"); return }
	var req struct {
		DriverUserID string `json:"driver_user_id" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil { dto.BadRequest(c, err.Error()); return }
	driverUserID, err := uuid.Parse(req.DriverUserID)
	if err != nil { dto.BadRequest(c, "invalid driver id"); return }
	if err := h.uc.AssignDriver(c.Request.Context(), orderID, driverUserID); err != nil {
		dto.Internal(c, err); return
	}
	dto.OK(c, gin.H{"message": "driver assigned"})
}

func (h *DispatcherHandler) GetActiveDrivers(c *gin.Context) {
	drivers, err := h.uc.GetActiveDrivers(c.Request.Context())
	if err != nil { dto.Internal(c, err); return }
	dto.OK(c, drivers)
}
