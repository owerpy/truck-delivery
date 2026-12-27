package handler

import (
	"context"
	"testing"

	"github.com/truck-delivery/platform/internal/domain/entity"
)

type fakeQuoter struct{ calls int }

func (f *fakeQuoter) Quote(_ context.Context, _ []string, _ entity.VehicleType, _ float64) (float64, error) {
	f.calls++
	return 10_000_000, nil
}

func TestAdJSONEstimate(t *testing.T) {
	kg := func(v float64) *float64 { return &v }
	cases := []struct {
		name    string
		ad      entity.BoardAd
		km, est bool
	}{
		{"кузов назван", entity.BoardAd{FromRegion: "Ташкент", ToRegion: "Навои", VehicleType: "open", WeightKg: kg(24000), PriceText: "6 млн"}, true, true},
		{"слово автора понимаем", entity.BoardAd{FromRegion: "Ташкент", ToRegion: "Навой", VehicleType: "open", PriceText: "700$"}, true, true},
		{"договорная — своей суммы не даём", entity.BoardAd{FromRegion: "Ташкент", ToRegion: "Навои", VehicleType: "open", PriceText: "Договорная"}, true, false},
		{"цены нет — своей суммы не даём", entity.BoardAd{FromRegion: "Ташкент", ToRegion: "Навои", VehicleType: "open"}, true, false},
		{"кузов не назван — не угадываем", entity.BoardAd{FromRegion: "Ташкент", ToRegion: "Навои", WeightKg: kg(15000), PriceText: "6 млн"}, true, false},
		{"вес не для этого кузова", entity.BoardAd{FromRegion: "Самарканд", ToRegion: "Кашкадарья", VehicleType: "isuzu_5", WeightKg: kg(16000), PriceText: "6 млн"}, true, false},
		{"место не из справочника", entity.BoardAd{FromRegion: "Ташкент", ToRegion: "Иличовка", VehicleType: "open"}, false, false},
		{"внутри области", entity.BoardAd{FromRegion: "Каракалпакстан", ToRegion: "Каракалпакстан", VehicleType: "open"}, false, false},
	}
	for _, c := range cases {
		h := NewBoardHandler(nil, &fakeQuoter{})
		out := h.adJSON(context.Background(), &c.ad, boardAdJSON(&c.ad))
		if _, ok := out["distance_km"]; ok != c.km {
			t.Errorf("%s: расстояние есть=%v, нужно %v", c.name, ok, c.km)
		}
		if _, ok := out["est_uzs"]; ok != c.est {
			t.Errorf("%s: ориентир есть=%v, нужно %v", c.name, ok, c.est)
		}
	}
}
