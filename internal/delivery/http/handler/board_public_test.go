package handler

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/truck-delivery/platform/internal/domain/entity"
)

// Водитель не должен узнать канал ни из одного поля ответа, админ – видит всё.
func TestPublicAdHidesChannel(t *testing.T) {
	ad := entity.BoardAd{
		FromRegion: "Ташкент", ToRegion: "Навои", CargoDesc: "Цемент @Fura_putak_n1", ContactPhone: "+998901234567", ContactUsername: "@fura_putak_n1",
		OriginalText:  "Ташкент – Навои, цемент 20 т\nТел 90 123 45 67\nГрузы Узбекистан\nhttps://t.me/Fura_putak_n1",
		SourceChannel: "@Fura_putak_n1", SourceLink: "https://t.me/Fura_putak_n1/77",
	}
	raw, _ := json.Marshal(publicAd(&ad, []string{"@other", "Грузы Узбекистан"}))
	low := strings.ToLower(string(raw))
	for _, bad := range []string{"fura_putak", "t.me", "source_", "грузы узбекистан"} {
		if strings.Contains(low, bad) {
			t.Errorf("водителю видно %q: %s", bad, raw)
		}
	}
	if !strings.Contains(low, "90 123 45 67") || !strings.Contains(low, "+998901234567") || !strings.Contains(low, "цемент 20 т") {
		t.Errorf("пропало нужное: %s", raw)
	}
	if a := boardAdJSON(&ad); a["source_channel"] != "@Fura_putak_n1" || a["original_text"] != ad.OriginalText {
		t.Errorf("админ потерял канал: %v", a)
	}
	ad.ContactUsername = "@ali_logist"
	if publicAd(&ad, nil)["contact_username"] != "@ali_logist" {
		t.Error("ник автора должен остаться")
	}

	for _, c := range []struct {
		ad   entity.BoardAd
		want bool
	}{
		{entity.BoardAd{ContactPhone: "+998901234567"}, true},
		{entity.BoardAd{ContactUsername: "@ali_logist"}, true},
		{entity.BoardAd{OriginalText: "Груз, звоните 90-123-45-67"}, true},
		{entity.BoardAd{ContactUsername: "@kanal", SourceChannel: "@kanal", OriginalText: "Груз 5 т @kanal"}, false},
	} {
		if got := reachable(publicAd(&c.ad, nil)); got != c.want {
			t.Errorf("связаться с автором: %v, ждали %v: %+v", got, c.want, c.ad)
		}
	}
}
