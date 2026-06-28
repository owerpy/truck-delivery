package fcm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"
)

// Sender отправляет push-уведомления.
//
// ВНИМАНИЕ (production): legacy HTTP-протокол FCM (fcm/send + Authorization: key=...)
// отключён Google. Для реальной доставки нужно перейти на FCM HTTP v1
// (OAuth2 service account, эндпоинт /v1/projects/<id>/messages:send).
// Здесь оставлен совместимый интерфейс с корректной обработкой ответа; при
// отсутствии FCM_SERVER_KEY отправка тихо пропускается (удобно для локальной разработки).
type Sender struct {
	serverKey string
	client    *http.Client
}

func New() *Sender {
	return &Sender{
		serverKey: os.Getenv("FCM_SERVER_KEY"),
		client:    &http.Client{Timeout: 10 * time.Second},
	}
}

type payload struct {
	To           string            `json:"to"`
	Notification notif             `json:"notification"`
	Data         map[string]string `json:"data,omitempty"`
}

type notif struct {
	Title string `json:"title"`
	Body  string `json:"body"`
}

func (s *Sender) Send(ctx context.Context, token, title, body string, data map[string]string) error {
	if s.serverKey == "" || token == "" {
		return nil
	}
	b, _ := json.Marshal(payload{To: token, Notification: notif{Title: title, Body: body}, Data: data})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		"https://fcm.googleapis.com/fcm/send", bytes.NewReader(b))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "key="+s.serverKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := s.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("fcm send failed: status=%d body=%s", resp.StatusCode, string(respBody))
	}
	return nil
}
