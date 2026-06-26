package sms

import (
	"context"
	"fmt"
)

// Sender — интерфейс отправки SMS.
// Реализации: EskizSender (production), StubSender (dev/test).
type Sender interface {
	Send(ctx context.Context, phone, message string) error
}

// ─── Stub (dev/test) ──────────────────────────────────────────────────────────

type StubSender struct{}

func NewStubSender() *StubSender { return &StubSender{} }

func (s *StubSender) Send(_ context.Context, phone, message string) error {
	fmt.Printf("[SMS STUB] to=%s msg=%q\n", phone, message)
	return nil
}

// ─── Eskiz UZ (production) ────────────────────────────────────────────────────
// https://eskiz.uz/

type EskizSender struct {
	email    string
	password string
	token    string
}

func NewEskizSender(email, password string) *EskizSender {
	return &EskizSender{email: email, password: password}
}

// Send отправляет SMS через Eskiz API.
// TODO: реализовать получение токена и отправку через API.
func (s *EskizSender) Send(ctx context.Context, phone, message string) error {
	// 1. POST https://notify.eskiz.uz/api/auth/login  → получить token
	// 2. POST https://notify.eskiz.uz/api/message/sms/send
	//    { "mobile_phone": phone, "message": message, "from": "4546" }
	return fmt.Errorf("EskizSender: not implemented yet")
}
