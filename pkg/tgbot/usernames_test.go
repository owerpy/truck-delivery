package tgbot

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type memNames struct {
	ids     []int64
	names   map[int64]string
	checked []int64
}

func (m *memNames) SaveUsername(_ context.Context, id int64, n string) error {
	m.names[id] = n
	return nil
}
func (m *memNames) UsernamesToCheck(context.Context, time.Duration, int) ([]int64, error) {
	return m.ids, nil
}
func (m *memNames) MarkUsernameChecked(_ context.Context, id int64) error {
	m.checked = append(m.checked, id)
	return nil
}

func TestSyncUsernames(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/getChat") {
			t.Errorf("людям при сверке ничего не шлём, а был запрос %s", r.URL.Path)
		}
		var q struct {
			ID int64 `json:"chat_id"`
		}
		_ = json.NewDecoder(r.Body).Decode(&q)
		switch q.ID {
		case 1:
			_, _ = w.Write([]byte(`{"ok":true,"result":{"id":1,"username":"sanjar_01"}}`))
		case 2:
			_, _ = w.Write([]byte(`{"ok":true,"result":{"id":2}}`))
		case 3:
			w.WriteHeader(http.StatusBadRequest)
		default:
			w.WriteHeader(http.StatusTooManyRequests)
		}
	}))
	defer srv.Close()
	b := &Bot{token: "t", api: srv.URL + "/bott", client: srv.Client()}
	m := &memNames{ids: []int64{1, 2, 3, 4, 1}, names: map[int64]string{}}
	n, err := b.syncUsernames(context.Background(), m, 0)
	if n != 3 || err == nil {
		t.Fatalf("на лимите Telegram надо остановиться: %d %v", n, err)
	}
	if m.names[1] != "sanjar_01" || m.names[2] != "" || len(m.checked) != 1 || m.checked[0] != 3 {
		t.Fatalf("ники %v, недоступные %v", m.names, m.checked)
	}
}

func TestHandleReportsUsername(t *testing.T) {
	b, _ := botOn(t)
	var order []string
	b.OnContact = func(context.Context, int64, string) string { order = append(order, "contact"); return "ок" }
	b.OnUser = func(_ context.Context, id int64, name string) { order = append(order, name) }
	u := msgFrom(5, "", &contact{PhoneNumber: "998901112233", UserID: 5})
	u.Message.From.Username = "nik_5"
	b.handle(context.Background(), u)
	// Сначала появляется контакт, потом к нему записывается ник.
	if strings.Join(order, ",") != "contact,nik_5" {
		t.Fatalf("порядок: %v", order)
	}
}
