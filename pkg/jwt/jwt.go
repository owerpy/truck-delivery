package jwt

import (
	"errors"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/truck-delivery/platform/internal/domain/entity"
)

type Claims struct {
	UserID uuid.UUID   `json:"user_id"`
	Role   entity.Role `json:"role"`
	jwt.RegisteredClaims
}

type Service struct {
	secret []byte
}

func NewService(secret string) *Service {
	return &Service{secret: []byte(secret)}
}

func (s *Service) Generate(userID uuid.UUID, role entity.Role, ttl time.Duration) (string, error) {
	return s.GenerateAt(userID, role, time.Now(), ttl)
}

// GenerateAt выдаёт токен, как будто в указанное время.
func (s *Service) GenerateAt(userID uuid.UUID, role entity.Role, now time.Time, ttl time.Duration) (string, error) {
	claims := &Claims{
		UserID: userID,
		Role:   role,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(now.Add(ttl)),
			IssuedAt:  jwt.NewNumericDate(now),
		},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := token.SignedString(s.secret)
	if err != nil {
		return "", fmt.Errorf("jwt.Generate: %w", err)
	}
	return signed, nil
}

func (s *Service) Parse(tokenStr string) (*Claims, error) {
	token, err := jwt.ParseWithClaims(tokenStr, &Claims{}, func(t *jwt.Token) (interface{}, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", t.Header["alg"])
		}
		return s.secret, nil
	})
	if err != nil {
		return nil, fmt.Errorf("jwt.Parse: %w", err)
	}

	claims, ok := token.Claims.(*Claims)
	if !ok || !token.Valid {
		return nil, fmt.Errorf("invalid token")
	}
	return claims, nil
}

// ParseRefresh принимает и просроченный токен продления, если он выдан не раньше
// чем keep назад: водитель, который месяц не открывал приложение, не должен снова
// входить по коду. Короткий токен доступа для этого не годится.
func (s *Service) ParseRefresh(tokenStr string, keep time.Duration) (*Claims, error) {
	claims, err := s.Parse(tokenStr)
	if err == nil {
		return claims, nil
	}
	if !errors.Is(err, jwt.ErrTokenExpired) {
		return nil, err
	}
	if claims, err = s.ParseExpired(tokenStr); err != nil {
		return nil, err
	}
	if claims.IssuedAt == nil || claims.ExpiresAt == nil || claims.ExpiresAt.Sub(claims.IssuedAt.Time) < refreshMin ||
		time.Since(claims.IssuedAt.Time) > keep {
		return nil, fmt.Errorf("jwt.ParseRefresh: %w", jwt.ErrTokenExpired)
	}
	return claims, nil
}

// refreshMin – токен доступа живёт сутки, токен продления – недели.
const refreshMin = 7 * 24 * time.Hour

// ParseExpired проверяет подпись, но не срок. Прав такой токен не даёт: им можно
// только узнать, чей он.
func (s *Service) ParseExpired(tokenStr string) (*Claims, error) {
	claims := &Claims{}
	_, err := jwt.NewParser(jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}), jwt.WithoutClaimsValidation()).
		ParseWithClaims(tokenStr, claims, func(*jwt.Token) (interface{}, error) { return s.secret, nil })
	if err != nil {
		return nil, fmt.Errorf("jwt.ParseExpired: %w", err)
	}
	return claims, nil
}
