package handler

import (
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/truck-delivery/platform/internal/delivery/http/dto"
	"github.com/truck-delivery/platform/internal/delivery/http/middleware"
	"github.com/truck-delivery/platform/internal/domain/entity"
	domainerrors "github.com/truck-delivery/platform/internal/domain/errors"
	"github.com/truck-delivery/platform/internal/domain/repository"
	ratingUC "github.com/truck-delivery/platform/internal/usecase/rating"
)

type RatingHandler struct {
	uc         ratingUC.UseCase
	driverRepo repository.DriverRepository
}

func NewRatingHandler(uc ratingUC.UseCase, driverRepo repository.DriverRepository) *RatingHandler {
	return &RatingHandler{uc: uc, driverRepo: driverRepo}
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

	err := h.uc.Rate(c.Request.Context(), ratingUC.RateInput{
		OrderID:    orderID,
		CustomerID: customerID,
		Score:      req.Score,
		Comment:    req.Comment,
	})
	if err != nil {
		switch {
		case domainerrors.Is(err, domainerrors.ErrRatingExists):
			dto.Fail(c, 409, "order already rated")
		case domainerrors.Is(err, domainerrors.ErrForbidden):
			dto.Forbidden(c)
		case domainerrors.Is(err, domainerrors.ErrInvalidInput):
			dto.BadRequest(c, "order must be completed and have a driver")
		default:
			dto.Internal(c, err)
		}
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

// GET /api/v1/ratings/my
// Для customer — оценки, которые он поставил; для driver — полученные им оценки.
func (h *RatingHandler) GetMyRatings(c *gin.Context) {
	requesterID := middleware.MustUserID(c)
	role := middleware.MustRole(c)

	var ratings []*entity.Rating
	var err error
	if role == entity.RoleDriver && h.driverRepo != nil {
		profile, perr := h.driverRepo.GetByUserID(c.Request.Context(), requesterID)
		if perr != nil {
			dto.OK(c, []dto.RatingResponse{})
			return
		}
		ratings, err = h.uc.GetByDriver(c.Request.Context(), profile.ID)
	} else {
		ratings, err = h.uc.GetByCustomer(c.Request.Context(), requesterID)
	}
	if err != nil {
		dto.Internal(c, err)
		return
	}

	out := make([]dto.RatingResponse, 0, len(ratings))
	for _, r := range ratings {
		out = append(out, dto.RatingResponse{
			ID:        r.ID.String(),
			OrderID:   r.OrderID.String(),
			DriverID:  r.DriverID.String(),
			Score:     r.Score,
			Comment:   r.Comment,
			CreatedAt: r.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
		})
	}
	dto.OK(c, out)
}
