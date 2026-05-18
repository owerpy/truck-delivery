package notification

import (
	"context"

	"github.com/google/uuid"
	"github.com/truck-delivery/platform/internal/domain/repository"
	"github.com/truck-delivery/platform/pkg/fcm"
)

type UseCase struct {
	userRepo repository.UserRepository
	fcm      *fcm.Sender
}

func New(userRepo repository.UserRepository, sender *fcm.Sender) *UseCase {
	return &UseCase{userRepo: userRepo, fcm: sender}
}

func (uc *UseCase) NotifyUser(ctx context.Context, userID uuid.UUID, title, body string, data map[string]string) {
	user, err := uc.userRepo.GetByID(ctx, userID)
	if err != nil || user.FCMToken == "" {
		return
	}
	uc.fcm.Send(ctx, user.FCMToken, title, body, data)
}
