package handler

import (
	"time"

	"github.com/gin-gonic/gin"
	"github.com/truck-delivery/platform/internal/delivery/http/dto"
	"github.com/truck-delivery/platform/internal/delivery/http/middleware"
	"github.com/truck-delivery/platform/internal/domain/entity"
	"github.com/truck-delivery/platform/internal/domain/repository"
)

// DriverStatsHandler отдаёт агрегированную статистику водителя
// (кол-во рейсов, рейсы за месяц, средний рейтинг) для экрана «Статистика».
// Денежные суммы намеренно НЕ возвращаются — водитель и заказчик
// договариваются о цене вне приложения.
type DriverStatsHandler struct {
	orderRepo  repository.OrderRepository
	driverRepo repository.DriverRepository
	ratingRepo repository.RatingRepository
	userRepo   repository.UserRepository
	fleetRepo  repository.FleetRepository
}

func NewDriverStatsHandler(
	orderRepo repository.OrderRepository,
	driverRepo repository.DriverRepository,
	ratingRepo repository.RatingRepository,
	userRepo repository.UserRepository,
	fleetRepo repository.FleetRepository,
) *DriverStatsHandler {
	return &DriverStatsHandler{
		orderRepo:  orderRepo,
		driverRepo: driverRepo,
		ratingRepo: ratingRepo,
		userRepo:   userRepo,
		fleetRepo:  fleetRepo,
	}
}

// GetMyStats godoc
// @Summary      Статистика водителя
// @Description  Кол-во завершённых рейсов, рейсы за текущий месяц, средний рейтинг
// @Tags         drivers
// @Produce      json
// @Success      200 {object} map[string]interface{}
// @Router       /drivers/me/stats [get]
func (h *DriverStatsHandler) GetMyStats(c *gin.Context) {
	userID := middleware.MustUserID(c)

	profile, err := h.driverRepo.GetByUserID(c.Request.Context(), userID)
	if err != nil {
		dto.Internal(c, err)
		return
	}

	completed := entity.OrderStatusCompleted

	// Все завершённые рейсы водителя
	allFilter := repository.OrderFilter{
		DriverID: &profile.ID,
		Status:   &completed,
		Limit:    1000,
		Offset:   0,
	}
	orders, total, err := h.orderRepo.List(c.Request.Context(), allFilter)
	if err != nil {
		dto.Internal(c, err)
		return
	}

	// Рейсы за текущий месяц считаем по CreatedAt
	tripsThisMonth := 0
	now := time.Now()
	for _, o := range orders {
		if o.CreatedAt.Year() == now.Year() && o.CreatedAt.Month() == now.Month() {
			tripsThisMonth++
		}
	}

	// Средний рейтинг
	var avgRating float64
	var totalRatings int
	if summary, rerr := h.ratingRepo.GetSummaryByDriverID(c.Request.Context(), profile.ID); rerr == nil && summary != nil {
		avgRating = summary.Average
		totalRatings = summary.TotalRatings
	}

	inviteCode := ""
	if u, uerr := h.userRepo.GetByID(c.Request.Context(), userID); uerr == nil && u != nil {
		inviteCode = u.InviteCode
	}

	// Инфо об автопарке, если водитель в нём состоит.
	fleetName := ""
	fleetOwnerName := ""
	fleetOwnerPhone := ""
	if profile.FleetID != nil {
		if fl, ferr := h.fleetRepo.GetByID(c.Request.Context(), *profile.FleetID); ferr == nil && fl != nil {
			fleetName = fl.Name
			if owner, oerr := h.userRepo.GetByID(c.Request.Context(), fl.OwnerID); oerr == nil && owner != nil {
				fleetOwnerName = owner.FullName
				fleetOwnerPhone = owner.Phone
				if fleetName == "" && owner.CompanyName != nil {
					fleetName = *owner.CompanyName
				}
			}
		}
	}

	dto.OK(c, gin.H{
		"total_trips":       total,
		"trips_this_month":  tripsThisMonth,
		"avg_rating":        avgRating,
		"total_ratings":     totalRatings,
		"invite_code":       inviteCode,
		"in_fleet":          profile.FleetID != nil,
		"fleet_name":        fleetName,
		"fleet_owner_name":  fleetOwnerName,
		"fleet_owner_phone": fleetOwnerPhone,
	})
}
