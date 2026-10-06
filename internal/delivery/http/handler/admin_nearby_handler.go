package handler

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/truck-delivery/platform/internal/delivery/http/dto"
	"github.com/truck-delivery/platform/internal/domain/repository"
)

// NearbyHandler — админские операции «кто рядом с точкой»: посмотреть водителей
// в радиусе и позвать их на заявку push-уведомлением.
type NearbyHandler struct {
	geoRepo repository.GeoRepository
	push    Pusher
}

// Pusher — отправитель push (реализуется pkg/fcm.Sender).
type Pusher interface {
	Send(ctx context.Context, token, title, body string, data map[string]string) error
	Enabled() bool
}

func NewNearbyHandler(geoRepo repository.GeoRepository, push Pusher) *NearbyHandler {
	return &NearbyHandler{geoRepo: geoRepo, push: push}
}

// Свежесть координат по умолчанию: водителей, не выходивших на связь дольше,
// не показываем — их местоположение уже неизвестно. Меняется параметром
// fresh_hours: если водители выходят на связь редко, окно стоит расширить.
const nearbyFreshDefault = 2 * time.Hour

func freshWindow(c *gin.Context) time.Duration {
	h, err := strconv.Atoi(c.Query("fresh_hours"))
	if err != nil || h <= 0 || h > 72 {
		return nearbyFreshDefault
	}
	return time.Duration(h) * time.Hour
}

// GET /admin/drivers/nearby?lat=&lng=&radius_km=
func (h *NearbyHandler) List(c *gin.Context) {
	lat, lng, radius, ok := nearbyParams(c)
	if !ok {
		return
	}
	list, err := h.geoRepo.NearbyDrivers(c.Request.Context(), lat, lng, radius, freshWindow(c))
	if err != nil {
		dto.Internal(c, err)
		return
	}
	out := make([]gin.H, 0, len(list))
	for _, d := range list {
		out = append(out, gin.H{
			"user_id":     d.UserID.String(),
			"full_name":   d.FullName,
			"phone":       d.Phone,
			"lat":         d.Lat,
			"lng":         d.Lng,
			"distance_km": round1(d.DistanceKm),
			"seen_at":     d.SeenAt.Format(time.RFC3339),
			"can_push":    d.FCMToken != "",
		})
	}
	dto.OK(c, out)
}

// POST /admin/drivers/nearby/notify {lat, lng, radius_km, title, body, order_id}
func (h *NearbyHandler) Notify(c *gin.Context) {
	var req struct {
		Lat      float64 `json:"lat" binding:"required"`
		Lng      float64 `json:"lng" binding:"required"`
		RadiusKm float64 `json:"radius_km"`
		Title    string  `json:"title"`
		Body     string  `json:"body"`
		OrderID  string  `json:"order_id"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		dto.BadRequest(c, err.Error())
		return
	}
	if req.RadiusKm <= 0 || req.RadiusKm > 500 {
		req.RadiusKm = 50
	}
	if req.Title == "" {
		req.Title = "Заявка рядом с вами"
	}
	if req.Body == "" {
		req.Body = "Откройте приложение — появилась заявка поблизости"
	}
	if !h.push.Enabled() {
		dto.BadRequest(c, "push не настроен (нет ключа FCM)")
		return
	}

	ctx := c.Request.Context()
	list, err := h.geoRepo.NearbyDrivers(ctx, req.Lat, req.Lng, req.RadiusKm, freshWindow(c))
	if err != nil {
		dto.Internal(c, err)
		return
	}
	data := map[string]string{"type": "nearby_order"}
	if req.OrderID != "" {
		data["order_id"] = req.OrderID
	}

	sent, failed, skipped := 0, 0, 0
	for _, d := range list {
		if d.FCMToken == "" {
			skipped++ // приложение не зарегистрировало токен — звать некуда
			continue
		}
		if err := h.push.Send(ctx, d.FCMToken, req.Title, req.Body, data); err != nil {
			failed++
			continue
		}
		sent++
	}
	dto.OK(c, gin.H{
		"found": len(list), "sent": sent, "failed": failed, "no_token": skipped,
	})
}

func nearbyParams(c *gin.Context) (lat, lng, radius float64, ok bool) {
	lat, err1 := floatQuery(c, "lat")
	lng, err2 := floatQuery(c, "lng")
	if err1 != nil || err2 != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "нужны параметры lat и lng"})
		return 0, 0, 0, false
	}
	radius, err := floatQuery(c, "radius_km")
	if err != nil || radius <= 0 || radius > 500 {
		radius = 50
	}
	return lat, lng, radius, true
}

func floatQuery(c *gin.Context, key string) (float64, error) {
	return strconv.ParseFloat(c.Query(key), 64)
}

func round1(v float64) float64 { return float64(int(v*10+0.5)) / 10 }
