package handler

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/truck-delivery/platform/internal/domain/entity"
	"github.com/truck-delivery/platform/internal/usecase/board"
)

type truckBoard struct {
	board.UseCase
	ads []*entity.BoardAd
}

func (b truckBoard) ListAds(context.Context, entity.BoardFilter) ([]*entity.BoardAd, error) {
	return b.ads, nil
}
func (b truckBoard) ListChannels(context.Context, bool) ([]*entity.BoardChannel, error) {
	return []*entity.BoardChannel{{Channel: "@Fura_test", Title: "Fura test"}}, nil
}

type truckRule struct{ on bool }

func (r *truckRule) TrucksRule(context.Context) (bool, error) { return r.on, nil }
func (r *truckRule) SetTrucksRule(_ context.Context, on bool) error {
	r.on = on
	return nil
}

func TestTrucksForCustomers(t *testing.T) {
	gin.SetMode(gin.TestMode)
	now := time.Date(2026, 12, 29, 12, 0, 0, 0, tashkent)
	ad := func(hoursAgo int, phone, vehicle, from, to, text string) *entity.BoardAd {
		return &entity.BoardAd{ID: uuid.New(), Kind: entity.BoardKindTruck, FromRegion: from, ToRegion: to, FromCountry: "UZ", VehicleType: vehicle,
			ContactPhone: phone, OriginalText: text, SourceChannel: "@Fura_test", SourceLink: "https://t.me/Fura_test/1", CreatedAt: now.Add(-time.Duration(hoursAgo) * time.Hour)}
	}
	rule := &truckRule{}
	h := NewTruckHandler(truckBoard{ads: []*entity.BoardAd{
		ad(1, "+998900000001", "isuzu_10", "Ташкент", "Ферганская долина", "Toshkentdan vodiy tomonga bo'sh Isuzu bor 7 tonnali, ertaga. @Fura_test"),
		ad(3, "+998900000001", "isuzu_10", "Ташкент", "Ферганская долина", "Toshkentdan vodiyga bo'sh Isuzu bor"), // тот же водитель
		ad(4, "+998900000002", "", "Ташкент", "Наманган", "Men logistman, Isuzu mashina topib bera olaman"),
		ad(60, "+998900000003", "labo", "Навои", "Самарканд", "Navoiydan Samarqandga labo bo'sh"),
		ad(5, "", "labo", "Навои", "Самарканд", "Navoiydan Samarqandga labo bo'sh"),
		ad(6, "+998900000004", "labo", "Навои", "Самарканд", "Navoiydan Samarqand Toshkentgacha Labo mashinamiz bo'sh"),
	}}, rule)
	h.now = func() time.Time { return now }
	call := func(f gin.HandlerFunc, body string) (map[string]any, string) {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest("PUT", "/", strings.NewReader(body))
		f(c)
		var r struct{ Data map[string]any }
		_ = json.Unmarshal(w.Body.Bytes(), &r)
		return r.Data, w.Body.String()
	}
	if d, raw := call(h.List, ""); d["on"] != false || len(d["trucks"].([]any)) != 0 {
		t.Fatalf("пока не включили, машин не показываем: %s", raw)
	}
	if d, raw := call(h.AdminGet, ""); d["count"] != 2.0 || d["on"] != false {
		t.Fatalf("админ видит, сколько машин готово: %s", raw)
	}
	if _, raw := call(h.Put, `{}`); rule.on || !strings.Contains(raw, "error") {
		t.Fatalf("пустой запрос ничего не включает: %s", raw)
	}
	if d, _ := call(h.Put, `{"on":true}`); d["on"] != true {
		t.Fatal("не включилось")
	}
	d, raw := call(h.List, "")
	list := d["trucks"].([]any)
	if len(list) != 2 {
		t.Fatalf("машин %d, ждали 2: %s", len(list), raw)
	}
	if strings.Contains(strings.ToLower(raw), "fura") || strings.Contains(raw, "t.me") || strings.Contains(raw, "original_text") {
		t.Fatalf("заказчик не должен видеть, откуда объявление: %s", raw)
	}
	a, b := list[0].(map[string]any), list[1].(map[string]any)
	if a["weight_kg"] != 7000.0 || a["free_on"] != "2026-12-30" || len(a["to_covers"].([]any)) != 3 || len(a["from_covers"].([]any)) != 2 {
		t.Errorf("первая машина: %v", a)
	}
	if to := b["to"].([]any); len(to) != 2 || b["weight_kg"] != nil || b["capacity_kg"] == 0.0 {
		t.Errorf("вторая машина: %v", b)
	}
}
