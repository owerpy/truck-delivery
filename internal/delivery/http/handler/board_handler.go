package handler

import (
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/truck-delivery/platform/internal/delivery/http/dto"
	"github.com/truck-delivery/platform/internal/domain/entity"
	"github.com/truck-delivery/platform/internal/usecase/board"
)

type BoardHandler struct {
	uc board.UseCase
}

func NewBoardHandler(uc board.UseCase) *BoardHandler {
	return &BoardHandler{uc: uc}
}

func boardAdJSON(a *entity.BoardAd) gin.H {
	h := gin.H{
		"id":               a.ID.String(),
		"kind":             a.Kind,
		"from_region":      a.FromRegion,
		"to_region":        a.ToRegion,
		"from_country":     a.FromCountry,
		"to_country":       a.ToCountry,
		"cargo_desc":       a.CargoDesc,
		"vehicle_type":     a.VehicleType,
		"price_text":       a.PriceText,
		"date_text":        a.DateText,
		"contact_phone":    a.ContactPhone,
		"contact_username": a.ContactUsername,
		"lang":             a.Lang,
		"original_text":    a.OriginalText,
		"source_channel":   a.SourceChannel,
		"source_link":      a.SourceLink,
		"created_at":       a.CreatedAt.Format(time.RFC3339),
	}
	if a.WeightKg != nil {
		h["weight_kg"] = *a.WeightKg
	}
	if a.PostedAt != nil {
		h["posted_at"] = a.PostedAt.Format(time.RFC3339)
	}
	return h
}

func boardChannelJSON(c *entity.BoardChannel) gin.H {
	return gin.H{
		"id":        c.ID.String(),
		"channel":   c.Channel,
		"title":     c.Title,
		"is_active": c.IsActive,
		"added_at":  c.AddedAt.Format(time.RFC3339),
	}
}

// ── Водитель: лента доски ──

// GET /board/ads?kind=&from_country=&from_region=&to_country=&to_region=&vehicle_type=&limit=&offset=
func (h *BoardHandler) ListAds(c *gin.Context) {
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "30"))
	offset, _ := strconv.Atoi(c.DefaultQuery("offset", "0"))

	f := entity.BoardFilter{
		Kind:        c.Query("kind"), // "", "cargo", "truck"
		FromCountry: c.Query("from_country"),
		FromRegion:  c.Query("from_region"),
		ToCountry:   c.Query("to_country"),
		ToRegion:    c.Query("to_region"),
		VehicleType: c.Query("vehicle_type"),
		Limit:       limit,
		Offset:      offset,
	}

	ads, err := h.uc.ListAds(c.Request.Context(), f)
	if err != nil {
		dto.BadRequest(c, err.Error())
		return
	}
	out := make([]gin.H, 0, len(ads))
	for _, a := range ads {
		out = append(out, boardAdJSON(a))
	}
	dto.OK(c, out)
}

// GET /board/ads/:id
func (h *BoardHandler) GetAd(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		dto.BadRequest(c, "bad id")
		return
	}
	a, err := h.uc.GetAd(c.Request.Context(), id)
	if err != nil {
		dto.NotFound(c)
		return
	}
	dto.OK(c, boardAdJSON(a))
}

// ── Админ: управление каналами ──

// GET /admin/board/channels
func (h *BoardHandler) ListChannels(c *gin.Context) {
	list, err := h.uc.ListChannels(c.Request.Context(), false)
	if err != nil {
		dto.BadRequest(c, err.Error())
		return
	}
	out := make([]gin.H, 0, len(list))
	for _, ch := range list {
		out = append(out, boardChannelJSON(ch))
	}
	dto.OK(c, out)
}

// POST /admin/board/channels {channel, title}
func (h *BoardHandler) AddChannel(c *gin.Context) {
	var req struct {
		Channel string `json:"channel" binding:"required"`
		Title   string `json:"title"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		dto.BadRequest(c, err.Error())
		return
	}
	ch, err := h.uc.AddChannel(c.Request.Context(), req.Channel, req.Title)
	if err != nil {
		dto.BadRequest(c, err.Error())
		return
	}
	dto.Created(c, boardChannelJSON(ch))
}

// PATCH /admin/board/channels/:id {is_active}
func (h *BoardHandler) SetChannelActive(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		dto.BadRequest(c, "bad id")
		return
	}
	var req struct {
		IsActive bool `json:"is_active"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		dto.BadRequest(c, err.Error())
		return
	}
	if err := h.uc.SetChannelActive(c.Request.Context(), id, req.IsActive); err != nil {
		dto.BadRequest(c, err.Error())
		return
	}
	dto.OK(c, gin.H{"ok": true})
}

// DELETE /admin/board/channels/:id
func (h *BoardHandler) DeleteChannel(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		dto.BadRequest(c, "bad id")
		return
	}
	if err := h.uc.DeleteChannel(c.Request.Context(), id); err != nil {
		dto.BadRequest(c, err.Error())
		return
	}
	dto.OK(c, gin.H{"ok": true})
}

// GET /board/routes?from_region=&to_region=&max_legs=&max_detour_km=&vehicle_type=
//
// Подбор выгодного маршрута: кроме прямого груза предлагает цепочки с
// догрузом через промежуточные области — часто они приносят заметно больше.
func (h *BoardHandler) FindRoutes(c *gin.Context) {
	from := strings.TrimSpace(c.Query("from_region"))
	to := strings.TrimSpace(c.Query("to_region"))
	if from == "" || to == "" {
		dto.BadRequest(c, "нужны from_region и to_region")
		return
	}
	if from == to {
		dto.BadRequest(c, "откуда и куда совпадают")
		return
	}

	legs, _ := strconv.Atoi(c.Query("max_legs"))
	detour, _ := strconv.ParseFloat(c.Query("max_detour_km"), 64)
	fresh, _ := strconv.Atoi(c.Query("fresh_hours"))

	res, err := h.uc.FindRoutes(c.Request.Context(), board.RouteParams{
		From:        from,
		To:          to,
		MaxLegs:     legs,
		MaxDetourKm: detour,
		VehicleType: c.Query("vehicle_type"),
		FreshHours:  fresh,
	})
	if err != nil {
		dto.Internal(c, err)
		return
	}

	out := gin.H{
		"from":      res.From,
		"to":        res.To,
		"direct_km": round1f(res.DirectKm),
		"scanned":   res.Scanned,
		"options":   make([]gin.H, 0, len(res.Options)),
	}
	if res.BestDirect != nil {
		out["best_direct_usd"] = round1f(res.BestDirect.TotalUSD)
	}
	opts := make([]gin.H, 0, len(res.Options))
	for _, o := range res.Options {
		legsOut := make([]gin.H, 0, len(o.Legs))
		for _, l := range o.Legs {
			item := boardAdJSON(l.Ad)
			item["price_usd"] = round1f(l.PriceUSD)
			item["price_known"] = l.Price.Known()
			item["leg_km"] = round1f(l.Km)
			legsOut = append(legsOut, item)
		}
		opts = append(opts, gin.H{
			"legs":       legsOut,
			"legs_count": len(o.Legs),
			"total_usd":  round1f(o.TotalUSD),
			"all_priced": o.AllPriced,
			"total_km":   round1f(o.TotalKm),
			"detour_km":  round1f(o.DetourKm),
			"gain_usd":   round1f(o.GainUSD),
		})
	}
	out["options"] = opts
	dto.OK(c, out)
}

func round1f(v float64) float64 {
	if v < 0 {
		return -float64(int(-v*10+0.5)) / 10
	}
	return float64(int(v*10+0.5)) / 10
}
