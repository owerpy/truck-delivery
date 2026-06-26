package fcm

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"os"
)

type Sender struct{ serverKey string }

func New() *Sender { return &Sender{serverKey: os.Getenv("FCM_SERVER_KEY")} }

type payload struct {
	To           string            `json:"to"`
	Notification notif             `json:"notification"`
	Data         map[string]string `json:"data,omitempty"`
}
type notif struct{ Title, Body string }

func (s *Sender) Send(ctx context.Context, token, title, body string, data map[string]string) error {
	if s.serverKey == "" || token == "" {
		return nil
	}
	b, _ := json.Marshal(payload{To: token, Notification: notif{title, body}, Data: data})
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost,
		"https://fcm.googleapis.com/fcm/send", bytes.NewReader(b))
	req.Header.Set("Authorization", "key="+s.serverKey)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil { return err }
	defer resp.Body.Close()
	return nil
}
