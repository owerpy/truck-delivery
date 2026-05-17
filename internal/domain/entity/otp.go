package entity

import (
	"time"

	"github.com/google/uuid"
)

type OTPChannel string

const (
	OTPChannelSMS      OTPChannel = "sms"
	OTPChannelTelegram OTPChannel = "telegram"
)

const OTPTTLMinutes = 5

type OTP struct {
	ID        uuid.UUID
	Phone     string
	Code      string
	Channel   OTPChannel
	IsUsed    bool
	ExpiresAt time.Time
	CreatedAt time.Time
}

func NewOTP(phone, code string, channel OTPChannel) *OTP {
	now := time.Now()
	return &OTP{
		ID:        uuid.New(),
		Phone:     phone,
		Code:      code,
		Channel:   channel,
		IsUsed:    false,
		ExpiresAt: now.Add(OTPTTLMinutes * time.Minute),
		CreatedAt: now,
	}
}

func (o *OTP) IsValid(code string) bool {
	return !o.IsUsed && time.Now().Before(o.ExpiresAt) && o.Code == code
}

func (o *OTP) MarkUsed() {
	o.IsUsed = true
}
