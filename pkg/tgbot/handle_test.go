package tgbot

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type sentMsg struct {
	ChatID int64           `json:"chat_id"`
	Text   string          `json:"text"`
	Markup json.RawMessage `json:"reply_markup"`
}

// botOn — бот, который вместо Telegram пишет в подставной сервер.
func botOn(t *testing.T) (*Bot, *[]sentMsg) {
	t.Helper()
	var got []sentMsg
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var m sentMsg
		_ = json.Unmarshal(body, &m)
		got = append(got, m)
		_, _ = w.Write([]byte(`{"ok":true,"result":{}}`))
	}))
	t.Cleanup(srv.Close)
	b := &Bot{token: "t", api: srv.URL + "/bott", client: srv.Client()}
	return b, &got
}

func msgFrom(id int64, text string, c *contact) update {
	return update{Message: &message{From: &tgUser{ID: id}, Chat: &chat{ID: id}, Text: text, Contact: c}}
}

func TestStartWithPayloadReachesHandler(t *testing.T) {
	b, got := botOn(t)
	var seen string
	b.OnStart = func(_ context.Context, _ int64, payload string) (string, bool) {
		seen = payload
		return "Поделитесь номером, чтобы получить код", true
	}
	b.handle(context.Background(), msgFrom(5, "/start login_AbC-12_x", nil))
	if seen != "login_AbC-12_x" {
		t.Fatalf("параметр ссылки должен дойти до обработчика целиком: %q", seen)
	}
	if len(*got) != 1 || !strings.Contains(string((*got)[0].Markup), "request_contact") {
		t.Fatalf("ответ с кнопкой «Поделиться номером»: %+v", *got)
	}
}

func TestPlainStartAndUnknownPayloadGreet(t *testing.T) {
	b, got := botOn(t)
	b.OnStart = func(context.Context, int64, string) (string, bool) { return "", true }
	b.handle(context.Background(), msgFrom(5, "/start", nil))
	b.handle(context.Background(), msgFrom(5, "/start promo", nil))
	if len(*got) != 2 {
		t.Fatalf("на /start бот отвечает всегда, ответов %d", len(*got))
	}
	for _, m := range *got {
		if !strings.Contains(m.Text, "поделитесь номером") || !strings.Contains(string(m.Markup), "request_contact") {
			t.Fatalf("обычное приветствие с кнопкой: %+v", m)
		}
	}
	// Похожая команда не должна считаться стартом.
	b.handle(context.Background(), msgFrom(5, "/startx", nil))
	if len(*got) != 2 {
		t.Fatal("/startx — не команда старта")
	}
}

func TestContactReplyReplacesDefault(t *testing.T) {
	b, got := botOn(t)
	b.OnContact = func(_ context.Context, _ int64, phone string) string {
		if phone != "+998901234567" {
			t.Fatalf("номер должен прийти с плюсом: %q", phone)
		}
		return "Ваш код для входа: 123456"
	}
	b.handle(context.Background(), msgFrom(5, "", &contact{PhoneNumber: "998901234567", UserID: 5}))
	if len(*got) != 1 || !strings.Contains((*got)[0].Text, "123456") || !strings.Contains(string((*got)[0].Markup), "remove_keyboard") {
		t.Fatalf("бот отправляет ответ обработчика и убирает кнопку: %+v", *got)
	}
	// Пустой ответ — прежнее "номер получен".
	b.OnContact = func(context.Context, int64, string) string { return "" }
	b.handle(context.Background(), msgFrom(5, "", &contact{PhoneNumber: "+998901234567", UserID: 5}))
	if len(*got) != 2 || !strings.Contains((*got)[1].Text, "Номер получен") {
		t.Fatalf("обычный ответ: %+v", (*got)[len(*got)-1])
	}
}

func TestForeignContactIsRefusedWithHint(t *testing.T) {
	b, got := botOn(t)
	called := false
	b.OnContact = func(context.Context, int64, string) string { called = true; return "" }
	// Контакт другого человека из адресной книги: его номер принимать нельзя.
	b.handle(context.Background(), msgFrom(5, "", &contact{PhoneNumber: "+998930000000", UserID: 77}))
	if called {
		t.Fatal("чужой контакт не должен привязываться")
	}
	if len(*got) != 1 || !strings.Contains((*got)[0].Text, "собственный номер") {
		t.Fatalf("бот объясняет, что нужен свой номер: %+v", *got)
	}
}

// Панель открывается только тем, кому можно; остальным бот молчит, как на любой чужой текст.
func TestAdminCommand(t *testing.T) {
	b, got := botOn(t)
	b.webappURL = "https://truck.example/tma/?x=1"
	b.OnAdmin = func(_ context.Context, id int64) bool { return id == 7 }
	b.handle(context.Background(), msgFrom(5, "/admin", nil))
	if len(*got) != 0 {
		t.Fatalf("постороннему ответили: %+v", *got)
	}
	b.handle(context.Background(), msgFrom(7, "/admin", nil))
	if len(*got) != 1 || !strings.Contains(string((*got)[0].Markup), `"url":"https://truck.example/admin/"`) {
		t.Fatalf("владельцу – кнопка с панелью: %+v", *got)
	}
	group := msgFrom(7, "/admin", nil)
	group.Message.Chat.ID = -100
	b.handle(context.Background(), group)
	if len(*got) != 1 {
		t.Fatal("в группе панель не предлагаем")
	}
	b.webappURL = ""
	b.handle(context.Background(), msgFrom(7, "/admin", nil))
	if len(*got) != 1 {
		t.Fatal("без адреса мини-аппа кнопку не собрать")
	}
}
