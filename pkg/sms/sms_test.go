package sms

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

// fakeEskiz — подставной Eskiz: выдаёт токены по порядку, принимает SMS
// только с текущим токеном и запоминает последнее отправленное.
type fakeEskiz struct {
	logins   atomic.Int32
	token    atomic.Value // string
	lastForm atomic.Value // map[string]string
	reply    atomic.Value // func(w) — особый ответ на отправку
}

func (f *fakeEskiz) handler(t *testing.T) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/auth/login", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		if r.Form.Get("email") != "me@example.com" || r.Form.Get("password") != "secret&pass" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"message":"Invalid credentials"}`))
			return
		}
		n := f.logins.Add(1)
		tok := "tok" + string(rune('0'+n))
		f.token.Store(tok)
		_, _ = w.Write([]byte(`{"message":"token_generated","data":{"token":"` + tok + `"}}`))
	})
	mux.HandleFunc("/api/message/sms/send", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+f.token.Load().(string) {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_ = r.ParseForm()
		f.lastForm.Store(map[string]string{
			"mobile_phone": r.Form.Get("mobile_phone"),
			"message":      r.Form.Get("message"),
			"from":         r.Form.Get("from"),
		})
		if fn, ok := f.reply.Load().(func(http.ResponseWriter)); ok && fn != nil {
			fn(w)
			return
		}
		_, _ = w.Write([]byte(`{"id":"x","message":"Waiting for SMS provider","status":"waiting"}`))
	})
	return mux
}

func newFake(t *testing.T) (*fakeEskiz, *EskizSender) {
	t.Helper()
	f := &fakeEskiz{}
	f.token.Store("")
	srv := httptest.NewServer(f.handler(t))
	t.Cleanup(srv.Close)
	s := NewEskizSender("me@example.com", "secret&pass", "").WithBaseURL(srv.URL + "/api")
	return f, s
}

func TestEskizSendsNormalizedPhoneAndText(t *testing.T) {
	f, s := newFake(t)
	text := OTPText("", "482913")
	if err := s.Send(context.Background(), "+998 (90) 123-45-67", text); err != nil {
		t.Fatalf("отправка: %v", err)
	}
	got := f.lastForm.Load().(map[string]string)
	if got["mobile_phone"] != "998901234567" {
		t.Fatalf("номер без плюса и пробелов, получили %q", got["mobile_phone"])
	}
	if got["message"] != "Код для входа в Truck Delivery: 482913. Никому его не сообщайте." {
		t.Fatalf("текст SMS: %q", got["message"])
	}
	if got["from"] != "4546" {
		t.Fatalf("отправитель по умолчанию 4546, получили %q", got["from"])
	}
	// второе SMS — без нового входа, токен держим в памяти
	if err := s.Send(context.Background(), "998901234567", text); err != nil {
		t.Fatal(err)
	}
	if n := f.logins.Load(); n != 1 {
		t.Fatalf("вход в Eskiz должен быть один, было %d", n)
	}
}

func TestEskizRefreshesExpiredToken(t *testing.T) {
	f, s := newFake(t)
	if err := s.Send(context.Background(), "998901234567", "x"); err != nil {
		t.Fatal(err)
	}
	f.token.Store("rotated-on-server") // старый токен больше не действует
	// Eskiz отдаёт 401 → отправитель входит заново (получает новый токен)
	// и повторяет отправку.
	if err := s.Send(context.Background(), "998901234567", "x"); err != nil {
		t.Fatalf("после 401 должен войти заново и отправить: %v", err)
	}
	if n := f.logins.Load(); n != 2 {
		t.Fatalf("ждали повторный вход, входов %d", n)
	}
}

func TestEskizRejectionCarriesReason(t *testing.T) {
	f, s := newFake(t)
	f.reply.Store(func(w http.ResponseWriter) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"message":"Этот смс текст еще не прошел модерацию","status":"error"}`))
	})
	err := s.Send(context.Background(), "998901234567", "x")
	if err == nil || !strings.Contains(err.Error(), "не прошел модерацию") {
		t.Fatalf("в ошибке должна быть причина от Eskiz, получили %v", err)
	}
}

func TestEskizCheckWrongPassword(t *testing.T) {
	_, s := newFake(t)
	s.password = "wrong"
	if err := s.Check(context.Background()); err == nil {
		t.Fatal("неверный пароль должен давать ошибку при проверке")
	}
}

func TestDisabledSender(t *testing.T) {
	if err := NewDisabledSender().Send(context.Background(), "998901234567", "x"); !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("ждали ErrNotConfigured, получили %v", err)
	}
}

func TestOTPTextTemplate(t *testing.T) {
	if got := OTPText("Truck Delivery: kirish kodi {code}", "111222"); got != "Truck Delivery: kirish kodi 111222" {
		t.Fatalf("шаблон из настроек: %q", got)
	}
	if got := OTPText("без кода", "111222"); !strings.Contains(got, "111222") {
		t.Fatalf("шаблон без {code} — берём текст по умолчанию: %q", got)
	}
}
