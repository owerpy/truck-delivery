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

func TestChoices(t *testing.T) {
	type call struct{ path, body string }
	var got []call
	status := 200
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		got = append(got, call{r.URL.Path, string(b)})
		w.WriteHeader(status)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()
	b := &Bot{token: "t0ken", api: srv.URL + "/bott0ken", client: srv.Client()}
	ctx := context.Background()

	if err := b.SendChoices(ctx, 7, "Нужна?", []Choice{{"Да", "st:y:1"}, {"Нет", "st:n:1"}}); err != nil ||
		!strings.Contains(got[0].body, `[[{"callback_data":"st:y:1","text":"Да"}],[{"callback_data":"st:n:1","text":"Нет"}]]`) {
		t.Fatalf("кнопки: %v %+v", err, got)
	}

	var u update
	raw := `{"update_id":1,"callback_query":{"id":"q1","from":{"id":7},"data":"st:y:1","message":{"message_id":42,"text":"Нужна?","chat":{"id":7}}}}`
	if err := json.Unmarshal([]byte(raw), &u); err != nil {
		t.Fatal(err)
	}
	var who int64
	reply := "Ищем дальше"
	b.OnChoice = func(_ context.Context, id int64, data string) string { who = id; return reply + " " + data }
	got = nil
	b.handle(ctx, u)
	if who != 7 || len(got) != 2 || !strings.HasSuffix(got[0].path, "/answerCallbackQuery") || !strings.HasSuffix(got[1].path, "/editMessageText") ||
		!strings.Contains(got[1].body, `"message_id":42`) || !strings.Contains(got[1].body, `Нужна?\n\nИщем дальше st:y:1`) || strings.Contains(got[1].body, "reply_markup") {
		t.Fatalf("ответ заменяет кнопки: %+v", got)
	}
	b.OnChoice = func(context.Context, int64, string) string { return "" }
	got = nil
	b.handle(ctx, u)
	if len(got) != 1 || !strings.Contains(got[0].body, "попробуйте") {
		t.Fatalf("не вышло – кнопки остаются, человек об этом знает: %+v", got)
	}

	got = nil
	if err := b.SendFile(ctx, 7, "Заявки 2026-12-27.xlsx", "", []byte("PK..")); err != nil || !strings.HasSuffix(got[0].path, "/sendDocument") ||
		!strings.Contains(got[0].body, "Заявки 2026-12-27.xlsx") || !strings.Contains(got[0].body, "PK..") {
		t.Fatalf("файл: %v %+v", err, got)
	}
	status = 403
	if b.SendFile(ctx, 7, "a.xlsx", "", nil) == nil {
		t.Fatal("отказ Telegram – ошибка")
	}
	srv.Close()
	if err := b.SendMessage(ctx, 7, "x"); err == nil || strings.Contains(err.Error(), "t0ken") {
		t.Fatalf("в ошибке не должно быть токена: %v", err)
	}
}
