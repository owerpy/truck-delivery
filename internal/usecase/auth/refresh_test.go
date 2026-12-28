package auth

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/truck-delivery/platform/internal/domain/entity"
	"github.com/truck-delivery/platform/pkg/jwt"
)

type usersByID struct {
	fakeUsers
	u *entity.User
}

func (f *usersByID) GetByID(context.Context, uuid.UUID) (*entity.User, error) { return f.u, nil }

// Месяцы без захода водителя не разлогинивают, сотрудника панели и заблокированного – да.
func TestRefreshAfterLongBreak(t *testing.T) {
	const day = 24 * time.Hour
	for _, c := range []struct {
		name   string
		role   entity.Role
		status entity.UserStatus
		ttl    time.Duration
		ok     bool
	}{
		{"водитель, срок вышел", entity.RoleDriver, entity.UserStatusActive, 30 * day, true},
		{"заказчик, срок вышел", entity.RoleCustomer, entity.UserStatusActive, 30 * day, true},
		{"сотрудник, срок вышел", entity.RoleAdmin, entity.UserStatusActive, 30 * day, false},
		{"заблокированный", entity.RoleDriver, entity.UserStatusBlocked, 30 * day, false},
		{"токен доступа", entity.RoleDriver, entity.UserStatusActive, day, false},
	} {
		s := newStand()
		svc := jwt.NewService("секрет")
		u := &entity.User{ID: uuid.New(), Role: c.role, Status: c.status, IsVerified: true}
		s.uc.jwtSvc, s.uc.accessTTL, s.uc.refreshTTL = svc, day, 30*day
		s.uc.userRepo = &usersByID{u: u}
		tok, err := svc.GenerateAt(u.ID, u.Role, time.Now().Add(-c.ttl-20*day), c.ttl)
		if err != nil {
			t.Fatal(err)
		}
		p, err := s.uc.RefreshToken(context.Background(), tok)
		if (err == nil) != c.ok {
			t.Errorf("%s: %v", c.name, err)
		}
		if c.ok {
			if p == nil {
				continue
			}
			if _, err := svc.Parse(p.RefreshToken); err != nil {
				t.Errorf("%s: новый токен не живой: %v", c.name, err)
			}
		}
	}
}
