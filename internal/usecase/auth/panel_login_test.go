package auth

import (
	"context"
	"errors"
	"testing"

	"github.com/truck-delivery/platform/internal/domain/entity"
	domainerrors "github.com/truck-delivery/platform/internal/domain/errors"
)

// Через Telegram пароль не спрашивают, поэтому в панель так войти нельзя.
func TestTelegramAuthNeverOpensPanel(t *testing.T) {
	s := newStand()
	s.tg.contacts[chatA] = phone
	if _, err := s.uc.TelegramAuth(context.Background(), chatA, entity.RoleAdmin); !errors.Is(err, domainerrors.ErrForbidden) {
		t.Fatalf("вход в панель через Telegram: %v", err)
	}
}
