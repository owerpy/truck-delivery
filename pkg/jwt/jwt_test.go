package jwt

import (
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/truck-delivery/platform/internal/domain/entity"
)

func TestParseRefresh(t *testing.T) {
	const day = 24 * time.Hour
	s := NewService("секрет")
	make := func(secret string, issued, ttl time.Duration) string {
		at := time.Now().Add(-issued)
		tok, _ := jwt.NewWithClaims(jwt.SigningMethodHS256, &Claims{UserID: uuid.New(), Role: entity.RoleDriver,
			RegisteredClaims: jwt.RegisteredClaims{IssuedAt: jwt.NewNumericDate(at), ExpiresAt: jwt.NewNumericDate(at.Add(ttl))}}).SignedString([]byte(secret))
		return tok
	}
	for name, c := range map[string]struct {
		tok string
		ok  bool
	}{
		"живой": {make("секрет", day, 30*day), true},
		"не заходил два месяца":      {make("секрет", 60*day, 30*day), true},
		"не заходил больше года":     {make("секрет", 366*day, 30*day), false},
		"просроченный токен доступа": {make("секрет", 2*day, day), false},
		"чужая подпись":              {make("чужой", day, 30*day), false},
		"чужая подпись и просрочен":  {make("чужой", 60*day, 30*day), false},
		"мусор": {"abc", false},
	} {
		cl, err := s.ParseRefresh(c.tok, 365*day)
		if (err == nil) != c.ok {
			t.Errorf("%s: %v", name, err)
		}
		if c.ok && (cl.UserID == uuid.Nil || cl.Role != entity.RoleDriver) {
			t.Errorf("%s: пустые данные %+v", name, cl)
		}
	}
	if _, err := s.Parse(make("секрет", 60*day, 30*day)); err == nil {
		t.Error("обычная проверка не должна принимать просроченный")
	}
}
