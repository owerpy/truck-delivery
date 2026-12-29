package handler

import (
	"context"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/truck-delivery/platform/internal/delivery/http/dto"
	"github.com/truck-delivery/platform/internal/domain/entity"
	"github.com/truck-delivery/platform/internal/usecase/board"
	"github.com/truck-delivery/platform/internal/usecase/tariff"
	"github.com/truck-delivery/platform/pkg/adparse"
	"github.com/truck-delivery/platform/pkg/adtext"
	"github.com/truck-delivery/platform/pkg/geo"
)

// TruckRule – включён ли показ свободных машин.
type TruckRule interface {
	TrucksRule(ctx context.Context) (bool, error)
	SetTrucksRule(ctx context.Context, on bool) error
}

// TruckHandler – объявления водителей "есть машина" для заказчиков.
type TruckHandler struct {
	board *BoardHandler
	rule  TruckRule
	now   func() time.Time
}

func NewTruckHandler(uc board.UseCase, rule TruckRule) *TruckHandler {
	return &TruckHandler{board: NewBoardHandler(uc, nil), rule: rule, now: time.Now}
}

// truckFresh – дольше двух суток водитель без груза не стоит: звонить уже незачем.
const truckFresh = 48 * time.Hour

// truckState – почему машину видят или не видят заказчики: shown, logist, old, empty.
func truckState(a *entity.BoardAd, now time.Time) string {
	posted := a.CreatedAt
	if a.PostedAt != nil {
		posted = *a.PostedAt
	}
	day, named := adparse.FreeOn(a.OriginalText, posted.In(tashkent))
	switch {
	case adparse.IsLogist(a.OriginalText):
		return "logist"
	case a.FromRegion == "" || a.ContactPhone == "" && a.ContactUsername == "" && adtext.Phone(a.OriginalText) == "":
		return "empty"
	case now.Sub(posted) > truckFresh && !(named && now.Before(day.Add(24*time.Hour))):
		return "old"
	}
	return "shown"
}

// truckJSON – машина для заказчика. Откуда объявление взято, знает только админ.
func truckJSON(a *entity.BoardAd, names []string, now time.Time) gin.H {
	pub := publicAd(a, names)
	out := gin.H{}
	for _, k := range []string{"id", "from_region", "from_region_uz", "from_country", "from_place", "from_place_uz",
		"vehicle_type", "contact_phone", "contact_username", "lang", "created_at"} {
		out[k] = pub[k]
	}
	posted := a.CreatedAt
	if a.PostedAt != nil {
		posted = *a.PostedAt
		out["created_at"] = posted.Format(time.RFC3339)
	}
	weight := adparse.Capacity(a.OriginalText)
	if weight == 0 && a.WeightKg != nil {
		weight = *a.WeightKg
	}
	if weight > 0 {
		out["weight_kg"] = weight
	}
	// Для подбора к заявке: вес из текста, иначе обычный для кузова. 0 – не знаем.
	out["capacity_kg"] = weight
	if weight == 0 && a.VehicleType != "" {
		out["capacity_kg"] = tariff.CapacityKg(entity.VehicleType(a.VehicleType))
	}
	goals := adparse.Goals(a.FromRegion, a.OriginalText)
	to := make([]gin.H, 0, len(goals)+1)
	covers := []string{}
	add := func(region, ru, uz string) {
		to = append(to, gin.H{"region": region, "region_uz": geo.RegionUz(region), "place": ru, "place_uz": uz})
		covers = append(covers, nearRegions(region)...)
	}
	for _, g := range goals {
		add(g.Region, g.Ru, g.Uz)
	}
	if len(goals) == 0 && a.ToRegion != "" {
		add(a.ToRegion, "", "")
	}
	out["to"], out["to_covers"], out["from_covers"] = to, covers, nearRegions(a.FromRegion)
	out["to_any"] = adparse.Anywhere(a.OriginalText)
	if day, ok := adparse.FreeOn(a.OriginalText, posted.In(tashkent)); ok && now.Before(day.Add(24*time.Hour)) {
		out["free_on"] = day.Format("2006-01-02")
	}
	return out
}

// nearRegions – области, в которые попадает место: долина – это три области,
// а Ташкент и область для машины одно и то же.
func nearRegions(region string) []string {
	switch region {
	case geo.Valley:
		return []string{"Фергана", "Андижан", "Наманган"}
	case "Ташкент", "Ташкентская область":
		return []string{"Ташкент", "Ташкентская область"}
	case "Узбекистан":
		return []string{"Ташкент", "Ташкентская область", "Самарканд", "Бухара", "Андижан", "Фергана", "Наманган", "Кашкадарья",
			"Сурхандарья", "Хорезм", "Навои", "Джизак", "Сырдарья", "Каракалпакстан"}
	}
	return []string{region}
}

func (h *TruckHandler) trucks(ctx context.Context) ([]gin.H, error) {
	ads, err := h.board.uc.ListAds(ctx, entity.BoardFilter{Kind: entity.BoardKindTruck, Limit: 300})
	if err != nil {
		return nil, err
	}
	names, now := h.board.channelNames(ctx), h.now()
	seen := map[string]bool{}
	out := []gin.H{}
	for _, a := range ads { // от новых к старым: повтор того же водителя пропускаем
		if truckState(a, now) != "shown" {
			continue
		}
		t := truckJSON(a, names, now)
		phone, _ := t["contact_phone"].(string)
		nick, _ := t["contact_username"].(string)
		if phone == "" && nick == "" {
			continue
		}
		key := phone + nick + "|" + a.VehicleType
		if phone != "" {
			key = phone + "|" + a.VehicleType
		}
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, t)
	}
	return out, nil
}

// GET /api/v1/board/trucks – свободные машины. on=false – показ выключен в админке.
func (h *TruckHandler) List(c *gin.Context) {
	on, err := h.rule.TrucksRule(c.Request.Context())
	if err != nil {
		dto.Internal(c, err)
		return
	}
	list := []gin.H{}
	if on {
		if list, err = h.trucks(c.Request.Context()); err != nil {
			dto.Internal(c, err)
			return
		}
	}
	dto.OK(c, gin.H{"on": on, "trucks": list})
}

// GET /api/v1/admin/rules/trucks – включён ли показ и сколько машин увидят заказчики.
func (h *TruckHandler) AdminGet(c *gin.Context) {
	on, err := h.rule.TrucksRule(c.Request.Context())
	if err != nil {
		dto.Internal(c, err)
		return
	}
	list, err := h.trucks(c.Request.Context())
	if err != nil {
		dto.Internal(c, err)
		return
	}
	dto.OK(c, gin.H{"on": on, "count": len(list)})
}

// PUT /api/v1/admin/rules/trucks {on}
func (h *TruckHandler) Put(c *gin.Context) {
	var req struct {
		On *bool `json:"on"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.On == nil {
		dto.BadRequest(c, "нужно on: true или false")
		return
	}
	if err := h.rule.SetTrucksRule(c.Request.Context(), *req.On); err != nil {
		dto.Internal(c, err)
		return
	}
	h.AdminGet(c)
}
