package handler

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/gorilla/websocket"
	"github.com/truck-delivery/platform/internal/delivery/http/middleware"
	"github.com/truck-delivery/platform/internal/domain/entity"
	"github.com/truck-delivery/platform/internal/domain/repository"
	"github.com/truck-delivery/platform/pkg/logger"
	"go.uber.org/zap"
)

var wsUpgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
	CheckOrigin:     func(r *http.Request) bool { return true },
}

type geoMessage struct {
	Lat      float64 `json:"lat"`
	Lng      float64 `json:"lng"`
	Accuracy float64 `json:"accuracy"`
	OrderID  *string `json:"order_id,omitempty"`
}

type GeoHandler struct{
	geoRepo    repository.GeoRepository
	driverRepo repository.DriverRepository
}

func NewGeoHandler(geoRepo repository.GeoRepository) *GeoHandler {
	return &GeoHandler{geoRepo: geoRepo}
}

func NewGeoHandlerWithDriver(geoRepo repository.GeoRepository, driverRepo repository.DriverRepository) *GeoHandler {
	return &GeoHandler{geoRepo: geoRepo, driverRepo: driverRepo}
}

// DriverStream godoc
// @Summary      WebSocket стрим геолокации водителя
// @Description  Водитель подключается по WebSocket и шлёт координаты каждые ~5 секунд.\n\nФормат сообщения: `{"lat":41.29,"lng":69.24,"accuracy":10.5,"order_id":"uuid"}`
// @Tags         Geo
// @Security     BearerAuth
// @Success      101  "WebSocket Upgrade"
// @Failure      401  {object}  map[string]string
// @Router       /ws/v1/driver/location [get]
func (h *GeoHandler) DriverStream(c *gin.Context) {
	conn, err := wsUpgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil { logger.Error("ws upgrade", zap.Error(err)); return }
	defer conn.Close()
	userID := middleware.MustUserID(c)

	// Резолвим driver_profile.id из user_id
	driverID := userID
	if h.driverRepo != nil {
		if profile, err := h.driverRepo.GetByUserID(c.Request.Context(), userID); err == nil {
			driverID = profile.ID
		}
	}

	conn.SetReadDeadline(time.Now().Add(60 * time.Second))
	conn.SetPongHandler(func(string) error {
		conn.SetReadDeadline(time.Now().Add(60 * time.Second))
		return nil
	})
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			_, msg, err := conn.ReadMessage()
			if err != nil { return }
			var geoMsg geoMessage
			if err := json.Unmarshal(msg, &geoMsg); err != nil { continue }
			var orderID *uuid.UUID
			if geoMsg.OrderID != nil {
				id, err := uuid.Parse(*geoMsg.OrderID)
				if err == nil { orderID = &id }
			}
			snap := entity.NewLocationSnapshot(driverID, orderID, geoMsg.Lat, geoMsg.Lng, geoMsg.Accuracy)
			if err := h.geoRepo.SaveSnapshot(c.Request.Context(), snap); err != nil {
				logger.Error("save geo snapshot", zap.Error(err))
			}
		}
	}()
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-done: return
		case <-ticker.C:
			if err := conn.WriteMessage(websocket.PingMessage, nil); err != nil { return }
		}
	}
}

// GetOrderLocation godoc
// @Summary      Текущие координаты трака по заявке
// @Description  Возвращает последние GPS координаты водителя по заявке
// @Tags         Geo
// @Produce      json
// @Security     BearerAuth
// @Param        id  path  string  true  "UUID заявки"
// @Success      200  {object}  map[string]interface{}
// @Failure      404  {object}  map[string]string "Координаты ещё не доступны"
// @Router       /api/v1/orders/{id}/location [get]
func (h *GeoHandler) GetOrderLocation(c *gin.Context) {
	orderID, err := uuid.Parse(c.Param("id"))
	if err != nil { c.JSON(http.StatusBadRequest, gin.H{"error": "invalid order id"}); return }
	snap, err := h.geoRepo.GetLatestByOrderID(c.Request.Context(), orderID)
	if err != nil {
		// Координат ещё нет — возвращаем 200 с null (не 404)
		c.JSON(http.StatusOK, gin.H{"data": nil})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": gin.H{
		"lat": snap.Lat, "lng": snap.Lng,
		"accuracy": snap.Accuracy,
		"updated_at": snap.CreatedAt.Format(time.RFC3339),
	}})
}
