package handler

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/truck-delivery/platform/internal/delivery/http/dto"
	"github.com/truck-delivery/platform/internal/domain/entity"
	"github.com/truck-delivery/platform/internal/domain/repository"
	adminUC "github.com/truck-delivery/platform/internal/usecase/admin"
	tariffUC "github.com/truck-delivery/platform/internal/usecase/tariff"
	"github.com/truck-delivery/platform/pkg/pagination"
)

// ─── Tariff Handler ───────────────────────────────────────────────────────────

type TariffHandler struct{ uc tariffUC.UseCase }

func NewTariffHandler(uc tariffUC.UseCase) *TariffHandler { return &TariffHandler{uc: uc} }

// GET /api/v1/admin/tariffs
func (h *TariffHandler) List(c *gin.Context) {
	tariffs, err := h.uc.List(c.Request.Context())
	if err != nil {
		dto.Internal(c, err)
		return
	}
	dto.OK(c, tariffs)
}

// POST /api/v1/admin/tariffs
func (h *TariffHandler) Create(c *gin.Context) {
	var req struct {
		// Пусто — тариф на любой маршрут для этого типа кузова
		FromRegion    string  `json:"from_region"`
		ToRegion      string  `json:"to_region"`
		VehicleType   string  `json:"vehicle_type"    binding:"required"`
		BasePriceUZS  float64 `json:"base_price_uzs"  binding:"required,gt=0"`
		PricePerKmUZS float64 `json:"price_per_km_uzs"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		dto.BadRequest(c, err.Error())
		return
	}

	t, err := h.uc.Create(c.Request.Context(), tariffUC.CreateInput{
		FromRegion:    req.FromRegion,
		ToRegion:      req.ToRegion,
		VehicleType:   entity.VehicleType(req.VehicleType),
		BasePriceUZS:  req.BasePriceUZS,
		PricePerKmUZS: req.PricePerKmUZS,
	})
	if err != nil {
		dto.Internal(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"data": t})
}

// PUT /api/v1/admin/tariffs/:id
func (h *TariffHandler) Update(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		dto.BadRequest(c, "invalid tariff id")
		return
	}
	var req struct {
		BasePriceUZS  float64 `json:"base_price_uzs"  binding:"required,gt=0"`
		PricePerKmUZS float64 `json:"price_per_km_uzs"`
		IsActive      bool    `json:"is_active"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		dto.BadRequest(c, err.Error())
		return
	}

	t, err := h.uc.Update(c.Request.Context(), id, tariffUC.UpdateInput{
		BasePriceUZS:  req.BasePriceUZS,
		PricePerKmUZS: req.PricePerKmUZS,
		IsActive:      req.IsActive,
	})
	if err != nil {
		dto.Internal(c, err)
		return
	}
	dto.OK(c, t)
}

// ─── Admin Handler ────────────────────────────────────────────────────────────

type AdminHandler struct{ uc adminUC.UseCase }

func NewAdminHandler(uc adminUC.UseCase) *AdminHandler { return &AdminHandler{uc: uc} }

// GET /api/v1/admin/users
func (h *AdminHandler) ListUsers(c *gin.Context) {
	var pg pagination.Params
	_ = c.ShouldBindQuery(&pg)
	pg.Normalize()

	filter := repository.UserFilter{Limit: pg.Limit, Offset: pg.Offset()}
	if r := c.Query("role"); r != "" {
		role := entity.Role(r)
		filter.Role = &role
	}
	users, total, err := h.uc.ListUsers(c.Request.Context(), filter)
	if err != nil {
		dto.Internal(c, err)
		return
	}
	// Отдаём явным списком полей: у entity.User нет json-тегов (панель видела
	// бы пустые значения), а push-токен наружу отдавать незачем.
	out := make([]gin.H, 0, len(users))
	for _, u := range users {
		item := gin.H{
			"id": u.ID.String(), "phone": u.Phone, "full_name": u.FullName,
			"role": string(u.Role), "user_type": string(u.UserType),
			"region": u.Region, "status": string(u.Status),
			"is_verified": u.IsVerified, "invite_code": u.InviteCode,
			"created_at": u.CreatedAt.Format(time.RFC3339),
		}
		if u.CompanyName != nil {
			item["company_name"] = *u.CompanyName
		}
		if u.LastSeenAt != nil {
			item["last_seen_at"] = u.LastSeenAt.Format(time.RFC3339)
			item["last_seen_source"] = u.LastSeenSource
		}
		out = append(out, item)
	}
	dto.OK(c, gin.H{
		"users":      out,
		"pagination": pagination.NewResponse(pg.Page, pg.Limit, total),
	})
}

// PATCH /api/v1/admin/users/:id/block
func (h *AdminHandler) BlockUser(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		dto.BadRequest(c, "invalid user id")
		return
	}
	if err := h.uc.BlockUser(c.Request.Context(), id); err != nil {
		dto.Internal(c, err)
		return
	}
	dto.NoContent(c)
}

// PATCH /api/v1/admin/users/:id/unblock
func (h *AdminHandler) UnblockUser(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		dto.BadRequest(c, "invalid user id")
		return
	}
	if err := h.uc.UnblockUser(c.Request.Context(), id); err != nil {
		dto.Internal(c, err)
		return
	}
	dto.NoContent(c)
}

// GET /api/v1/admin/orders
func (h *AdminHandler) ListOrders(c *gin.Context) {
	var pg pagination.Params
	_ = c.ShouldBindQuery(&pg)
	pg.Normalize()

	orders, total, err := h.uc.ListOrders(c.Request.Context(), repository.OrderFilter{
		Limit:  pg.Limit,
		Offset: pg.Offset(),
	})
	if err != nil {
		dto.Internal(c, err)
		return
	}

	result := make([]dto.OrderResponse, 0, len(orders))
	for _, o := range orders {
		result = append(result, mapOrder(o))
	}
	dto.OK(c, gin.H{
		"orders":     result,
		"pagination": pagination.NewResponse(pg.Page, pg.Limit, total),
	})
}

// GET /api/v1/admin/stats
func (h *AdminHandler) GetStats(c *gin.Context) {
	stats, err := h.uc.GetStats(c.Request.Context())
	if err != nil {
		dto.Internal(c, err)
		return
	}
	dto.OK(c, stats)
}

// Calculate godoc
// @Summary      Рассчитать стоимость перевозки
// @Tags         Tariffs
// @Accept       json
// @Produce      json
// @Param        body body object true "Параметры расчёта"
// @Success      200 {object} map[string]interface{}
// @Router       /api/v1/tariffs/calculate [post]
func (h *TariffHandler) Calculate(c *gin.Context) {
	var req struct {
		FromRegion  string  `json:"from_region"  binding:"required"`
		ToRegion    string  `json:"to_region"    binding:"required"`
		VehicleType string  `json:"vehicle_type" binding:"required"`
		WeightKg    float64 `json:"weight_kg"`
		VolumeM3    float64 `json:"volume_m3"`
		DistanceKm  float64 `json:"distance_km"`
		// Все точки маршрута по порядку, если их больше двух.
		Regions []string `json:"regions" binding:"max=20"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		dto.BadRequest(c, err.Error())
		return
	}
	result, err := h.uc.Calculate(c.Request.Context(), tariffUC.CalcInput{
		FromRegion:  req.FromRegion,
		ToRegion:    req.ToRegion,
		VehicleType: entity.VehicleType(req.VehicleType),
		WeightKg:    req.WeightKg,
		VolumeM3:    req.VolumeM3,
		DistanceKm:  req.DistanceKm,
		Regions:     req.Regions,
	})
	if err != nil {
		dto.Internal(c, err)
		return
	}
	dto.OK(c, result)
}
