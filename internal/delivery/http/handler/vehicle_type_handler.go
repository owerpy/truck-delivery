package handler

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/truck-delivery/platform/internal/delivery/http/dto"
	"github.com/truck-delivery/platform/internal/domain/entity"
	"github.com/truck-delivery/platform/internal/usecase/vehicle"
)

// VehicleTypeHandler — список машин для приложения, мини-аппа и админки.
type VehicleTypeHandler struct{ svc *vehicle.Service }

func NewVehicleTypeHandler(svc *vehicle.Service) *VehicleTypeHandler {
	return &VehicleTypeHandler{svc: svc}
}

// GET /api/v1/vehicle-types — без входа: список нужен уже при регистрации.
// Скрытые машины тоже отдаём, с пометкой: ими подписаны старые заявки.
func (h *VehicleTypeHandler) List(c *gin.Context) {
	out := make([]gin.H, 0, len(entity.Vehicles()))
	for _, v := range entity.Vehicles() {
		out = append(out, gin.H{
			"code": v.Code, "name_ru": v.NameRu, "name_uz": v.NameUz, "name_en": v.NameEn,
			"capacity_kg": v.CapacityKg, "by_weight": v.ByWeight, "hidden": v.Hidden,
			"icon": entity.VehicleIcons[v.Icon],
		})
	}
	c.Header("Cache-Control", "no-cache")
	dto.OK(c, out)
}

// GET /api/v1/admin/vehicle-types — то же для админки: с ценами, словами и набором иконок.
func (h *VehicleTypeHandler) AdminList(c *gin.Context) {
	dto.OK(c, gin.H{"vehicles": entity.Vehicles(), "icons": entity.VehicleIcons})
}

// POST /api/v1/admin/vehicle-types
func (h *VehicleTypeHandler) Create(c *gin.Context) {
	var v entity.VehicleSpec
	if err := c.ShouldBindJSON(&v); err != nil {
		dto.BadRequest(c, "проверьте данные машины")
		return
	}
	v, err := h.svc.Create(c.Request.Context(), v)
	if err != nil {
		h.fail(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"success": true, "data": v})
}

// PUT /api/v1/admin/vehicle-types/:id
func (h *VehicleTypeHandler) Update(c *gin.Context) {
	var v entity.VehicleSpec
	if err := c.ShouldBindJSON(&v); err != nil {
		dto.BadRequest(c, "проверьте данные машины")
		return
	}
	v.Code = c.Param("id")
	h.done(c, h.svc.Update(c.Request.Context(), v))
}

// PATCH /api/v1/admin/vehicle-types/:id {hidden}
func (h *VehicleTypeHandler) SetHidden(c *gin.Context) {
	var req struct {
		Hidden *bool `json:"hidden"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.Hidden == nil {
		dto.BadRequest(c, "нужно поле hidden")
		return
	}
	if v, ok := entity.VehicleType(c.Param("id")).Spec(); ok {
		c.Set("audit_target", v.Code)
	}
	h.done(c, h.svc.SetHidden(c.Request.Context(), c.Param("id"), *req.Hidden))
}

// PUT /api/v1/admin/vehicle-types {codes} — новый порядок.
func (h *VehicleTypeHandler) Reorder(c *gin.Context) {
	var req struct {
		Codes []string `json:"codes"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		dto.BadRequest(c, "нужен список машин")
		return
	}
	h.done(c, h.svc.Reorder(c.Request.Context(), req.Codes))
}

func (h *VehicleTypeHandler) done(c *gin.Context, err error) {
	if err != nil {
		h.fail(c, err)
		return
	}
	dto.OK(c, gin.H{"ok": true})
}

func (h *VehicleTypeHandler) fail(c *gin.Context, err error) {
	var in vehicle.ErrInput
	switch {
	case errors.As(err, &in):
		dto.BadRequest(c, in.Error())
	case errors.Is(err, vehicle.ErrNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "Машина не найдена. Обновите страницу."})
	default:
		dto.Internal(c, err)
	}
}
