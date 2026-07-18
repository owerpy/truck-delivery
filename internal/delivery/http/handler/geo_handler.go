package handler

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/gorilla/websocket"
	"github.com/truck-delivery/platform/internal/delivery/http/dto"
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

type GeoHandler struct {
	geoRepo    repository.GeoRepository
	driverRepo repository.DriverRepository
	orderRepo  repository.OrderRepository
}

func NewGeoHandlerWithDriver(geoRepo repository.GeoRepository, driverRepo repository.DriverRepository, orderRepo repository.OrderRepository) *GeoHandler {
	return &GeoHandler{geoRepo: geoRepo, driverRepo: driverRepo, orderRepo: orderRepo}
}

// PostLocation — приём точки обычным HTTP POST (надёжно в фоне, в отличие от WS).
// Тело: {lat, lng, accuracy, order_id?}
func (h *GeoHandler) PostLocation(c *gin.Context) {
	userID := middleware.MustUserID(c)

	// user_id → driver_profile.id (заявки ссылаются на профиль).
	driverID := userID
	if h.driverRepo != nil {
		if profile, err := h.driverRepo.GetByUserID(c.Request.Context(), userID); err == nil {
			driverID = profile.ID
		}
	}

	var req geoMessage
	if err := c.ShouldBindJSON(&req); err != nil {
		dto.BadRequest(c, err.Error())
		return
	}
	if req.Lat == 0 && req.Lng == 0 {
		dto.OK(c, gin.H{"message": "ignored"})
		return
	}

	var orderID *uuid.UUID
	if req.OrderID != nil {
		if id, err := uuid.Parse(*req.OrderID); err == nil {
			// Анти-спуфинг: привязываем к заказу, только если он назначен этому водителю.
			if h.orderRepo != nil {
				if ord, oerr := h.orderRepo.GetByID(c.Request.Context(), id); oerr == nil &&
					ord.AssignedDriverID != nil && *ord.AssignedDriverID == driverID {
					orderID = &id
				}
			} else {
				orderID = &id
			}
		}
	}

	snap := entity.NewLocationSnapshot(driverID, orderID, req.Lat, req.Lng, req.Accuracy)
	if err := h.geoRepo.SaveSnapshot(c.Request.Context(), snap); err != nil {
		dto.Internal(c, err)
		return
	}
	dto.OK(c, gin.H{"message": "saved"})
}

func (h *GeoHandler) DriverStream(c *gin.Context) {
	conn, err := wsUpgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		logger.Error("ws upgrade", zap.Error(err))
		return
	}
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
			if err != nil {
				return
			}
			var geoMsg geoMessage
			if err := json.Unmarshal(msg, &geoMsg); err != nil {
				continue
			}
			// Игнорируем служебные/пустые сообщения (например, {"token":...}).
			if geoMsg.Lat == 0 && geoMsg.Lng == 0 {
				continue
			}
			var orderID *uuid.UUID
			if geoMsg.OrderID != nil {
				id, err := uuid.Parse(*geoMsg.OrderID)
				if err == nil {
					// Анти-спуфинг: пишем точку к заказу, только если он назначен этому водителю.
					if h.orderRepo != nil {
						if ord, oerr := h.orderRepo.GetByID(c.Request.Context(), id); oerr == nil &&
							ord.AssignedDriverID != nil && *ord.AssignedDriverID == driverID {
							orderID = &id
						}
					} else {
						orderID = &id
					}
				}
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
		case <-done:
			return
		case <-ticker.C:
			if err := conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}

// GetOrderLocation — последние координаты по заявке. Доступ только участникам заявки.
func (h *GeoHandler) GetOrderLocation(c *gin.Context) {
	orderID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid order id"})
		return
	}

	// Проверка принадлежности заявки запрашивающему.
	requesterID := middleware.MustUserID(c)
	role := middleware.MustRole(c)
	if h.orderRepo != nil {
		ord, oerr := h.orderRepo.GetByID(c.Request.Context(), orderID)
		if oerr != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
			return
		}
		allowed := false
		switch role {
		case entity.RoleAdmin, entity.RoleDispatcher:
			allowed = true
		case entity.RoleCustomer:
			allowed = ord.CustomerID == requesterID
		case entity.RoleDriver:
			if h.driverRepo != nil {
				if p, perr := h.driverRepo.GetByUserID(c.Request.Context(), requesterID); perr == nil {
					allowed = ord.AssignedDriverID != nil && *ord.AssignedDriverID == p.ID
				}
			}
		}
		if !allowed {
			c.JSON(http.StatusForbidden, gin.H{"error": "forbidden"})
			return
		}
	}

	snap, err := h.geoRepo.GetLatestByOrderID(c.Request.Context(), orderID)
	if err != nil {
		// Координат ещё нет — отдаём 200 с null (клиент показывает «ожидаем»).
		c.JSON(http.StatusOK, gin.H{"data": nil})
		return
	}
	staleSeconds := int(time.Since(snap.CreatedAt).Seconds())
	if staleSeconds < 0 {
		staleSeconds = 0
	}
	c.JSON(http.StatusOK, gin.H{"data": gin.H{
		"lat": snap.Lat, "lng": snap.Lng,
		"accuracy":      snap.Accuracy,
		"updated_at":    snap.CreatedAt.Format(time.RFC3339),
		"stale_seconds": staleSeconds,
	}})
}
