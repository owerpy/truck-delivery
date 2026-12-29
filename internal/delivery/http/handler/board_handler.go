package handler

import (
	"context"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/truck-delivery/platform/internal/delivery/http/dto"
	"github.com/truck-delivery/platform/internal/domain/entity"
	"github.com/truck-delivery/platform/internal/usecase/board"
	"github.com/truck-delivery/platform/internal/usecase/tariff"
	"github.com/truck-delivery/platform/pkg/adparse"
	"github.com/truck-delivery/platform/pkg/adtext"
	"github.com/truck-delivery/platform/pkg/geo"
)

type BoardHandler struct {
	uc     board.UseCase
	quoter AdQuoter
}

// AdQuoter — ориентир цены перевозки (тарифы). nil — объявления отдаются без ориентира.
type AdQuoter interface {
	Quote(ctx context.Context, regions []string, vType entity.VehicleType, weightKg float64) (float64, error)
}

func NewBoardHandler(uc board.UseCase, quoter AdQuoter) *BoardHandler {
	return &BoardHandler{uc: uc, quoter: quoter}
}

// overloadLimit — насколько вес в объявлении может быть больше обычного для кузова.
// Больше — значит, кузов или вес распознаны неверно, и ориентир был бы выдумкой.
const overloadLimit = 1.35

// adJSON — объявление для водителя: к тексту автора добавляем расстояние и ориентир цены.
// Ориентир нужен только для сравнения с названной ценой: если автор пишет "договорная"
// или молчит о цене, свою сумму не подставляем.
// Ориентир даём, только когда кузов назван: на реальных объявлениях (декабрь 2026) он тогда
// расходился с ценой автора не больше чем на 30 %, а при угадывании кузова по весу — до 2,5 раза.
func (h *BoardHandler) adJSON(ctx context.Context, a *entity.BoardAd, out gin.H) gin.H {
	from, to := geo.Canonical(a.FromRegion), geo.Canonical(a.ToRegion)
	if from == to || !geo.KnownRegion(from) || !geo.KnownRegion(to) {
		return out
	}
	regions := []string{from, to}
	km := math.Round(geo.RouteKm(regions))
	if km <= 0 {
		return out
	}
	out["distance_km"] = km
	if !strings.ContainsAny(a.PriceText, "0123456789") {
		return out
	}
	v, weight := entity.VehicleType(a.VehicleType), 0.0
	if a.WeightKg != nil {
		weight = *a.WeightKg
	}
	limit := tariff.CapacityKg(v) * overloadLimit
	if h.quoter == nil || limit == 0 || weight > limit {
		return out
	}
	if est, err := h.quoter.Quote(ctx, regions, v, weight); err == nil && est > 0 {
		out["est_uzs"] = est
	}
	return out
}

// publicAd — объявление для водителя: груз, цена и как связаться с владельцем.
// Откуда оно взято и исходный текст видит только админ.
func publicAd(a *entity.BoardAd, channels []string) gin.H {
	names := append([]string{a.SourceChannel}, channels...)
	author := adtext.Author(a.ContactUsername, names)
	src := adtext.Source{Names: names, Author: author}
	out := boardAdJSON(a)
	delete(out, "source_channel")
	delete(out, "source_link")
	delete(out, "original_text")
	out["contact_username"] = author
	if a.ContactPhone == "" { // не распознали номер — текста водитель не увидит, достаём сами
		out["contact_phone"] = adtext.Phone(a.OriginalText)
	}
	cargo := adtext.Clean(a.CargoDesc, src)
	out["cargo_desc"], out["cargo_uz"] = cargo, adparse.CargoUz(cargo)
	out["price_text"] = adtext.Price(a.PriceText)
	return out
}

// reachable — есть ли как связаться с владельцем груза: без телефона и ника
// объявление для водителя бесполезно.
func reachable(ad gin.H) bool {
	return ad["contact_phone"] != "" || ad["contact_username"] != ""
}

// channelNames — ники и названия каналов доски, чтобы вырезать их из текста.
// Не прочитались — не страшно: ссылки и @ники убираем и без списка.
func (h *BoardHandler) channelNames(ctx context.Context) []string {
	list, err := h.uc.ListChannels(ctx, false)
	if err != nil {
		return nil
	}
	names := make([]string, 0, 2*len(list))
	for _, ch := range list {
		names = append(names, ch.Channel, ch.Title)
	}
	return names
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
	// Район под областью: "Джизак" и "Джизак, Заамин" для водителя разные места.
	own := adparse.Own(a.OriginalText)
	from, to := geo.Districts(a.FromRegion, a.ToRegion, own)
	h["from_region_uz"], h["to_region_uz"] = geo.RegionUz(a.FromRegion), geo.RegionUz(a.ToRegion)
	h["from_place"], h["from_place_uz"] = from.Ru, from.Uz
	h["to_place"], h["to_place_uz"] = to.Ru, to.Uz
	h["cargo_uz"] = adparse.CargoUz(a.CargoDesc)
	// "Тент или реф": подходит и второй кузов
	if bs := adparse.Bodies(own); len(bs) > 1 {
		h["vehicle_types"] = bs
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
	ads, ok := h.findAds(c)
	if !ok {
		return
	}
	ctx := c.Request.Context()
	names := h.channelNames(ctx)
	out := make([]gin.H, 0, len(ads))
	for _, a := range ads {
		if pub := publicAd(a, names); reachable(pub) {
			out = append(out, h.adJSON(ctx, a, pub))
		}
	}
	dto.OK(c, out)
}

// GET /admin/board/ads — то же, но с каналом и нетронутым текстом.
func (h *BoardHandler) AdminListAds(c *gin.Context) {
	ads, ok := h.findAds(c)
	if !ok {
		return
	}
	out := make([]gin.H, 0, len(ads))
	for _, a := range ads {
		item := h.adJSON(c.Request.Context(), a, boardAdJSON(a))
		if a.Kind == entity.BoardKindTruck { // видят ли машину заказчики, а если нет – почему
			item["truck_state"] = truckState(a, time.Now())
		}
		out = append(out, item)
	}
	dto.OK(c, out)
}

func (h *BoardHandler) findAds(c *gin.Context) ([]*entity.BoardAd, bool) {
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "30"))
	offset, _ := strconv.Atoi(c.DefaultQuery("offset", "0"))
	ads, err := h.uc.ListAds(c.Request.Context(), entity.BoardFilter{
		Kind:        c.Query("kind"), // "", "cargo", "truck"
		FromCountry: c.Query("from_country"),
		FromRegion:  c.Query("from_region"),
		ToCountry:   c.Query("to_country"),
		ToRegion:    c.Query("to_region"),
		VehicleType: c.Query("vehicle_type"),
		Limit:       limit,
		Offset:      offset,
	})
	if err != nil {
		dto.BadRequest(c, err.Error())
		return nil, false
	}
	return ads, true
}

// GET /board/ads/:id
func (h *BoardHandler) GetAd(c *gin.Context) {
	if a, ok := h.findAd(c); ok {
		ctx := c.Request.Context()
		dto.OK(c, h.adJSON(ctx, a, publicAd(a, h.channelNames(ctx))))
	}
}

// GET /admin/board/ads/:id
func (h *BoardHandler) AdminGetAd(c *gin.Context) {
	if a, ok := h.findAd(c); ok {
		dto.OK(c, h.adJSON(c.Request.Context(), a, boardAdJSON(a)))
	}
}

func (h *BoardHandler) findAd(c *gin.Context) (*entity.BoardAd, bool) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		dto.BadRequest(c, "bad id")
		return nil, false
	}
	a, err := h.uc.GetAd(c.Request.Context(), id)
	if err != nil {
		dto.NotFound(c)
		return nil, false
	}
	return a, true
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
	names := h.channelNames(c.Request.Context())
	opts := make([]gin.H, 0, len(res.Options))
	for _, o := range res.Options {
		legsOut := make([]gin.H, 0, len(o.Legs))
		for _, l := range o.Legs {
			item := publicAd(l.Ad, names)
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
