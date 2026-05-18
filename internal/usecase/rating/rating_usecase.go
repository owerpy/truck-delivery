package rating

import (
	"context"

	"github.com/google/uuid"
	domainerrors "github.com/truck-delivery/platform/internal/domain/errors"
	"github.com/truck-delivery/platform/internal/domain/entity"
	"github.com/truck-delivery/platform/internal/domain/repository"
)

type UseCase interface {
	Rate(ctx context.Context, in RateInput) error
	GetDriverSummary(ctx context.Context, driverID uuid.UUID) (*entity.DriverRatingSummary, error)
	GetByCustomer(ctx context.Context, customerID uuid.UUID) ([]*entity.Rating, error)
}

type RateInput struct {
	OrderID    uuid.UUID
	DriverID   uuid.UUID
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
	// Проверяем что заказ завершён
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

	// Проверяем что ещё не оценили
	exists, err := uc.ratingRepo.ExistsByOrderID(ctx, in.OrderID)
	if err != nil {
		return err
	}
	if exists {
		return domainerrors.ErrRatingExists
	}

	r, err := entity.NewRating(in.OrderID, in.DriverID, in.CustomerID, in.Score, in.Comment)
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
