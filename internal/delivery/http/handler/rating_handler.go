package handler

import (
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/truck-delivery/platform/internal/delivery/http/dto"
	"github.com/truck-delivery/platform/internal/delivery/http/middleware"
	domainerrors "github.com/truck-delivery/platform/internal/domain/errors"
	ratingUC "github.com/truck-delivery/platform/internal/usecase/rating"
)

type RatingHandler struct {
	uc ratingUC.UseCase
}

func NewRatingHandler(uc ratingUC.UseCase) *RatingHandler {
	return &RatingHandler{uc: uc}
}

// POST /api/v1/ratings
func (h *RatingHandler) Rate(c *gin.Context) {
	var req dto.RateDriverRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		dto.BadRequest(c, err.Error())
		return
	}

	customerID := middleware.MustUserID(c)

	orderID, _ := uuid.Parse(req.OrderID)
	driverID, _ := uuid.Parse(req.DriverID)

	err := h.uc.Rate(c.Request.Context(), ratingUC.RateInput{
		OrderID:    orderID,
		DriverID:   driverID,
		CustomerID: customerID,
		Score:      req.Score,
		Comment:    req.Comment,
	})
	if err != nil {
		if domainerrors.Is(err, domainerrors.ErrRatingExists) {
			dto.Fail(c, 409, "order already rated")
			return
		}
		if domainerrors.Is(err, domainerrors.ErrForbidden) {
			dto.Forbidden(c)
			return
		}
		dto.Internal(c, err)
		return
	}

	dto.OK(c, gin.H{"message": "rated"})
}

// GET /api/v1/drivers/:id/rating
func (h *RatingHandler) GetDriverRating(c *gin.Context) {
	driverID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		dto.BadRequest(c, "invalid driver id")
		return
	}

	summary, err := h.uc.GetDriverSummary(c.Request.Context(), driverID)
	if err != nil {
		dto.Internal(c, err)
		return
	}

	dto.OK(c, dto.RatingSummaryResponse{
		DriverID:     summary.DriverID.String(),
		Average:      summary.Average,
		TotalRatings: summary.TotalRatings,
	})
}

func (h *RatingHandler) GetMyRatings(c *gin.Context) {
	requesterID := middleware.MustUserID(c)
	ratings, err := h.uc.GetByCustomer(c.Request.Context(), requesterID)
	if err != nil { dto.Internal(c, err); return }
	dto.OK(c, ratings)
}
