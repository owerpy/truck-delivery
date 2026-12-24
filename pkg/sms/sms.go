package sms

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"
)

// Sender — интерфейс отправки SMS.
// Реализации: EskizSender (production), StubSender (dev/test).
type Sender interface {
	Send(ctx context.Context, phone, message string) error
}

// ErrNotConfigured — SMS на этом сервере не подключены. Отличаем от сбоя
// доставки: человеку честно говорим "войдите через Telegram", а не "ошибка".
var ErrNotConfigured = errors.New("sms: отправка не настроена")

// DefaultOTPText — текст SMS с кодом. Eskiz пропускает только тексты,
// одобренные в кабинете (раздел шаблонов), поэтому на бою его задают через
// SMS_OTP_TEXT ровно так, как его одобрили. {code} заменяется кодом.
// Кириллица уходит в UCS-2: в одном SMS 70 знаков, текст укладывается в одно.
const DefaultOTPText = "Код для входа в приложение Karvon: {code}. Никому его не сообщайте."

// OTPText подставляет код в шаблон. Шаблон без {code} бесполезен — тогда
// берём текст по умолчанию, чтобы код всё-таки дошёл.
func OTPText(template, code string) string {
	t := strings.TrimSpace(template)
	if !strings.Contains(t, "{code}") {
		t = DefaultOTPText
	}
	return strings.ReplaceAll(t, "{code}", code)
}

// ─── Disabled (боевой сервер без Eskiz) ───────────────────────────────────────

// DisabledSender — SMS не подключены. Заглушка на бою печатала бы коды в лог
// (это дыра) и отвечала "отправлено", хотя SMS никто не получал.
type DisabledSender struct{}

func NewDisabledSender() *DisabledSender { return &DisabledSender{} }

func (DisabledSender) Send(context.Context, string, string) error { return ErrNotConfigured }

// ─── Stub (dev/test) ──────────────────────────────────────────────────────────

type StubSender struct{}

func NewStubSender() *StubSender { return &StubSender{} }

func (s *StubSender) Send(_ context.Context, phone, message string) error {
	fmt.Printf("[SMS STUB] to=%s msg=%q\n", phone, message)
	return nil
}

// ─── Eskiz UZ (production) ────────────────────────────────────────────────────
// https://notify.eskiz.uz/api
//
// Токен живёт около месяца, поэтому держим его в памяти и обновляем лениво:
// при первой отправке и после каждого 401. Отдельного фонового обновления не
// заводим — SMS отправляются редко, и лишний цикл только усложнил бы отладку.

const (
	eskizBase       = "https://notify.eskiz.uz/api"
	eskizTimeout    = 15 * time.Second
	eskizMaxRetries = 1 // один повтор после обновления токена
)

type EskizSender struct {
	email    string
	password string
	from     string
	base     string // адрес API; в тестах — подставной сервер
	client   *http.Client

	mu    sync.Mutex
	token string
}

// NewEskizSender — отправка через Eskiz. from — подписанный у оператора
// альфа-номер; если не задан, используется общий «4546».
func NewEskizSender(email, password, from string) *EskizSender {
	if strings.TrimSpace(from) == "" {
		from = "4546"
	}
	return &EskizSender{
		email:    email,
		password: password,
		from:     from,
		base:     eskizBase,
		client:   &http.Client{Timeout: eskizTimeout},
	}
}

// WithBaseURL — другой адрес API (для тестов на подставном сервере).
func (s *EskizSender) WithBaseURL(u string) *EskizSender {
	s.base = strings.TrimRight(u, "/")
	return s
}

// Check проверяет, что Eskiz пускает с этими логином и паролем. Вызывается
// при старте сервера: о неверном пароле лучше узнать из лога сразу, а не от
// первого человека, которому не пришёл код.
func (s *EskizSender) Check(ctx context.Context) error {
	_, err := s.ensureToken(ctx, true)
	return err
}

func (s *EskizSender) Send(ctx context.Context, phone, message string) error {
	var lastErr error
	for attempt := 0; attempt <= eskizMaxRetries; attempt++ {
		token, err := s.ensureToken(ctx, attempt > 0)
		if err != nil {
			return fmt.Errorf("eskiz: авторизация: %w", err)
		}

		status, body, err := s.send(ctx, token, phone, message)
		if err != nil {
			return fmt.Errorf("eskiz: отправка: %w", err)
		}
		if status == http.StatusOK || status == http.StatusCreated {
			return nil
		}
		// Токен протух — обновим и попробуем ещё раз.
		if status == http.StatusUnauthorized || status == http.StatusForbidden {
			s.reset()
			lastErr = fmt.Errorf("eskiz: токен отклонён (%d)", status)
			continue
		}
		return fmt.Errorf("eskiz: ответ %d: %s", status, eskizMessage(body))
	}
	return lastErr
}

// ensureToken отдаёт действующий токен; force=true заставляет получить новый.
func (s *EskizSender) ensureToken(ctx context.Context, force bool) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.token != "" && !force {
		return s.token, nil
	}
	if s.email == "" || s.password == "" {
		return "", fmt.Errorf("не заданы ESKIZ_EMAIL и ESKIZ_PASSWORD")
	}

	form := strings.NewReader(
		"email=" + urlEscape(s.email) + "&password=" + urlEscape(s.password))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.base+"/auth/login", form)
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := s.client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	var out struct {
		Data struct {
			Token string `json:"token"`
		} `json:"data"`
		Message string `json:"message"`
	}
	buf := new(bytes.Buffer)
	_, _ = buf.ReadFrom(resp.Body)
	if err := json.Unmarshal(buf.Bytes(), &out); err != nil {
		return "", fmt.Errorf("ответ %d не разобран: %s", resp.StatusCode, trim(buf.Bytes()))
	}
	if out.Data.Token == "" {
		return "", fmt.Errorf("токен не получен (%d): %s", resp.StatusCode, out.Message)
	}
	s.token = out.Data.Token
	return s.token, nil
}

func (s *EskizSender) reset() {
	s.mu.Lock()
	s.token = ""
	s.mu.Unlock()
}

func (s *EskizSender) send(ctx context.Context, token, phone, message string) (int, []byte, error) {
	body := strings.NewReader(
		"mobile_phone=" + urlEscape(normalizePhone(phone)) +
			"&message=" + urlEscape(message) +
			"&from=" + urlEscape(s.from))

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.base+"/message/sms/send", body)
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Authorization", "Bearer "+token)

	resp, err := s.client.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	buf := new(bytes.Buffer)
	_, _ = buf.ReadFrom(resp.Body)
	return resp.StatusCode, buf.Bytes(), nil
}

// normalizePhone — Eskiz ждёт номер без плюса и пробелов: 998901234567.
func normalizePhone(p string) string {
	var b strings.Builder
	for _, r := range p {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// urlEscape — ручное экранирование, чтобы не тянуть net/url ради двух полей.
func urlEscape(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9',
			c == '-', c == '_', c == '.', c == '~':
			b.WriteByte(c)
		case c == ' ':
			b.WriteByte('+')
		default:
			b.WriteString(fmt.Sprintf("%%%02X", c))
		}
	}
	return b.String()
}

// eskizMessage достаёт поле message из ответа Eskiz: там причина отказа
// ("текст не прошёл модерацию", "недостаточно средств"). Иначе — сам ответ.
func eskizMessage(b []byte) string {
	var out struct {
		Message any `json:"message"`
	}
	if json.Unmarshal(b, &out) == nil && out.Message != nil {
		if m := strings.TrimSpace(fmt.Sprint(out.Message)); m != "" {
			return trim([]byte(m))
		}
	}
	return trim(b)
}

func trim(b []byte) string {
	s := strings.TrimSpace(string(b))
	if len(s) > 300 {
		return s[:300] + "…"
	}
	return s
}
