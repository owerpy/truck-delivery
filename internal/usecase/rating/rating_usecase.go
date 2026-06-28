package rating

import (
	"context"

	"github.com/google/uuid"
	"github.com/truck-delivery/platform/internal/domain/entity"
	domainerrors "github.com/truck-delivery/platform/internal/domain/errors"
	"github.com/truck-delivery/platform/internal/domain/repository"
)

type UseCase interface {
	Rate(ctx context.Context, in RateInput) error
	GetDriverSummary(ctx context.Context, driverID uuid.UUID) (*entity.DriverRatingSummary, error)
	GetByCustomer(ctx context.Context, customerID uuid.UUID) ([]*entity.Rating, error)
	GetByDriver(ctx context.Context, driverID uuid.UUID) ([]*entity.Rating, error)
}

type RateInput struct {
	OrderID    uuid.UUID
	CustomerID uuid.UUID
	Score      int
	Comment    string
}

type ratingUseCase struct {
	ratingRepo repository.RatingRepository
	orderRepo  repository.OrderRepository
}

func New(ratingRepo repository.RatingRepository, orderRepo repository.OrderRepository) UseCase {
	return &ratingUseCase{ratingRepo: ratingRepo, orderRepo: orderRepo}
}

func (uc *ratingUseCase) Rate(ctx context.Context, in RateInput) error {
	order, err := uc.orderRepo.GetByID(ctx, in.OrderID)
	if err != nil {
		return err
	}
	if order.Status != entity.OrderStatusCompleted {
		return domainerrors.ErrInvalidInput
	}
	if order.CustomerID != in.CustomerID {
		return domainerrors.ErrForbidden
	}
	// driver_id берётся из заказа, а не из запроса (защита от подмены).
	if order.AssignedDriverID == nil {
		return domainerrors.ErrInvalidInput
	}

	exists, err := uc.ratingRepo.ExistsByOrderID(ctx, in.OrderID)
	if err != nil {
		return err
	}
	if exists {
		return domainerrors.ErrRatingExists
	}

	r, err := entity.NewRating(in.OrderID, *order.AssignedDriverID, in.CustomerID, in.Score, in.Comment)
	if err != nil {
		return err
	}

	return uc.ratingRepo.Create(ctx, r)
}

func (uc *ratingUseCase) GetDriverSummary(ctx context.Context, driverID uuid.UUID) (*entity.DriverRatingSummary, error) {
	return uc.ratingRepo.GetSummaryByDriverID(ctx, driverID)
}

func (uc *ratingUseCase) GetByCustomer(ctx context.Context, customerID uuid.UUID) ([]*entity.Rating, error) {
	return uc.ratingRepo.GetByCustomer(ctx, customerID)
}

func (uc *ratingUseCase) GetByDriver(ctx context.Context, driverID uuid.UUID) ([]*entity.Rating, error) {
	return uc.ratingRepo.GetByDriver(ctx, driverID)
}
