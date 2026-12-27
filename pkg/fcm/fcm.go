package fcm

import (
	"bytes"
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"
)

// Sender отправляет push-уведомления через FCM HTTP v1 API.
//
// Аутентификация — OAuth2 по service-account (JSON из Firebase Console).
// Источник учётных данных (в порядке приоритета):
//  1. FCM_CREDENTIALS_FILE          — путь до service-account JSON
//  2. GOOGLE_APPLICATION_CREDENTIALS — стандартная переменная Google
//  3. FCM_CREDENTIALS_JSON          — весь JSON одной строкой
//
// Если учётные данные не заданы или некорректны — отправка тихо пропускается
// (удобно для локальной разработки, ничего не падает).
type Sender struct {
	sa         *serviceAccount
	privateKey *rsa.PrivateKey
	client     *http.Client

	mu          sync.Mutex
	accessToken string
	tokenExp    time.Time
}

// ErrGone – приложения на этом телефоне больше нет, токен не оживёт.
var ErrGone = errors.New("fcm: приложение удалено")

type serviceAccount struct {
	ProjectID   string `json:"project_id"`
	ClientEmail string `json:"client_email"`
	PrivateKey  string `json:"private_key"`
	TokenURI    string `json:"token_uri"`
}

func New() *Sender {
	s := &Sender{client: &http.Client{Timeout: 10 * time.Second}}
	raw := loadCredentials()
	if raw == nil {
		return s // push отключён
	}
	var sa serviceAccount
	if err := json.Unmarshal(raw, &sa); err != nil {
		return s
	}
	key, err := parsePrivateKey(sa.PrivateKey)
	if err != nil {
		return s
	}
	if sa.TokenURI == "" {
		sa.TokenURI = "https://oauth2.googleapis.com/token"
	}
	s.sa = &sa
	s.privateKey = key
	return s
}

// Enabled сообщает, настроена ли отправка (есть валидные учётные данные).
func (s *Sender) Enabled() bool { return s.sa != nil && s.privateKey != nil }

func loadCredentials() []byte {
	if p := os.Getenv("FCM_CREDENTIALS_FILE"); p != "" {
		if b, err := os.ReadFile(p); err == nil {
			return b
		}
	}
	if p := os.Getenv("GOOGLE_APPLICATION_CREDENTIALS"); p != "" {
		if b, err := os.ReadFile(p); err == nil {
			return b
		}
	}
	if j := os.Getenv("FCM_CREDENTIALS_JSON"); strings.TrimSpace(j) != "" {
		return []byte(j)
	}
	return nil
}

func parsePrivateKey(pemStr string) (*rsa.PrivateKey, error) {
	block, _ := pem.Decode([]byte(pemStr))
	if block == nil {
		return nil, fmt.Errorf("fcm: невалидный PEM приватного ключа")
	}
	if k, err := x509.ParsePKCS1PrivateKey(block.Bytes); err == nil {
		return k, nil
	}
	keyAny, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, err
	}
	rsaKey, ok := keyAny.(*rsa.PrivateKey)
	if !ok {
		return nil, fmt.Errorf("fcm: ключ не RSA")
	}
	return rsaKey, nil
}

func b64url(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

func (s *Sender) tokenValid() bool {
	return s.accessToken != "" && time.Now().Before(s.tokenExp.Add(-30*time.Second))
}

// getAccessToken возвращает OAuth2 access token (с кэшированием до истечения).
func (s *Sender) getAccessToken(ctx context.Context) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.tokenValid() {
		return s.accessToken, nil
	}

	now := time.Now()
	header := b64url([]byte(`{"alg":"RS256","typ":"JWT"}`))
	claims := map[string]any{
		"iss":   s.sa.ClientEmail,
		"scope": "https://www.googleapis.com/auth/firebase.messaging",
		"aud":   s.sa.TokenURI,
		"iat":   now.Unix(),
		"exp":   now.Add(time.Hour).Unix(),
	}
	cb, _ := json.Marshal(claims)
	signingInput := header + "." + b64url(cb)
	digest := sha256.Sum256([]byte(signingInput))
	sig, err := rsa.SignPKCS1v15(rand.Reader, s.privateKey, crypto.SHA256, digest[:])
	if err != nil {
		return "", err
	}
	assertion := signingInput + "." + b64url(sig)

	form := url.Values{}
	form.Set("grant_type", "urn:ietf:params:oauth:grant-type:jwt-bearer")
	form.Set("assertion", assertion)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.sa.TokenURI,
		strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := s.client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("fcm: oauth token failed: status=%d body=%s", resp.StatusCode, string(body))
	}
	var tr struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
	}
	if err := json.Unmarshal(body, &tr); err != nil {
		return "", err
	}
	s.accessToken = tr.AccessToken
	s.tokenExp = now.Add(time.Duration(tr.ExpiresIn) * time.Second)
	return s.accessToken, nil
}

type v1Message struct {
	Message v1Inner `json:"message"`
}

type v1Inner struct {
	Token        string            `json:"token"`
	Notification v1Notif           `json:"notification"`
	Data         map[string]string `json:"data,omitempty"`
	Android      v1Android         `json:"android"`
}

type v1Notif struct {
	Title string `json:"title"`
	Body  string `json:"body"`
}

type v1Android struct {
	Priority     string          `json:"priority"`
	Notification *v1AndroidNotif `json:"notification,omitempty"`
}

// v1AndroidNotif — Android-специфика: канал со звуком (тот же id, что в приложении),
// чтобы уведомления в фоне приходили со звуком и вибрацией.
type v1AndroidNotif struct {
	ChannelID string `json:"channel_id,omitempty"`
	Sound     string `json:"sound,omitempty"`
}

// Send отправляет одно уведомление на устройство по его FCM-токену.
func (s *Sender) Send(ctx context.Context, token, title, body string, data map[string]string) error {
	if !s.Enabled() || token == "" {
		return nil
	}
	msg := v1Message{Message: v1Inner{
		Token:        token,
		Notification: v1Notif{Title: title, Body: body},
		Data:         data,
		Android: v1Android{
			Priority: "high",
			Notification: &v1AndroidNotif{
				ChannelID: "high_importance_channel",
				Sound:     "default",
			},
		},
	}}
	return s.doSend(ctx, msg)
}

// SendData — ТИХИЙ push только с данными (без notification). Пробуждает
// приложение в фоне, но НЕ показывает уведомление в шторке. Для wake-push.
func (s *Sender) SendData(ctx context.Context, token string, data map[string]string) error {
	if !s.Enabled() || token == "" {
		return nil
	}
	msg := v1Message{Message: v1Inner{
		Token:   token,
		Data:    data,
		Android: v1Android{Priority: "high"},
	}}
	return s.doSend(ctx, msg)
}

func (s *Sender) doSend(ctx context.Context, msg v1Message) error {
	at, err := s.getAccessToken(ctx)
	if err != nil {
		return err
	}
	b, _ := json.Marshal(msg)

	endpoint := fmt.Sprintf("https://fcm.googleapis.com/v1/projects/%s/messages:send", s.sa.ProjectID)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(b))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+at)
	req.Header.Set("Content-Type", "application/json")

	resp, err := s.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		rb, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		if resp.StatusCode == http.StatusNotFound && strings.Contains(string(rb), "UNREGISTERED") {
			return ErrGone
		}
		return fmt.Errorf("fcm v1 send failed: status=%d body=%s", resp.StatusCode, string(rb))
	}
	return nil
}
