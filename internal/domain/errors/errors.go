package errors

import "errors"

// Sentinel errors для всего домена
var (
	ErrNotFound          = errors.New("not found")
	ErrAlreadyExists     = errors.New("already exists")
	ErrUnauthorized      = errors.New("unauthorized")
	ErrForbidden         = errors.New("forbidden")
	ErrInvalidInput      = errors.New("invalid input")
	ErrOTPInvalid        = errors.New("otp is invalid or expired")
	ErrOTPAlreadyUsed    = errors.New("otp already used")
	ErrTooManyAttempts   = errors.New("too many wrong codes")
	ErrDriverNotAvail    = errors.New("driver is not available")
	ErrOrderNotFound     = errors.New("order not found")
	ErrInvalidTransition = errors.New("invalid status transition")
	ErrRatingExists      = errors.New("order already rated")
	ErrNoDriversFound    = errors.New("no suitable drivers found")
)

// Is позволяет использовать errors.Is с нашими ошибками
func Is(err, target error) bool {
	return errors.Is(err, target)
}
