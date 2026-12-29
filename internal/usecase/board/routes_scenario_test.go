package board

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/truck-delivery/platform/internal/domain/entity"
)

// фальшивое хранилище: отдаёт заданный набор объявлений, фильтруя так же,
// как это делает SQL в ListAdsInCorridor
type fakeRepo struct {
	ads     []*entity.BoardAd
	updated int
}

func (f *fakeRepo) ListAdsInCorridor(_ context.Context, regions []string,
	vehicleType string, since time.Time, _ int) ([]*entity.BoardAd, error) {
	in := map[string]bool{}
	for _, r := range regions {
		in[r] = true
	}
	var out []*entity.BoardAd
	for _, a := range f.ads {
		if !in[a.FromRegion] || !in[a.ToRegion] || a.FromRegion == a.ToRegion {
			continue
		}
		if a.Kind != entity.BoardKindCargo || a.CreatedAt.Before(since) {
			continue
		}
		if vehicleType != "" && a.VehicleType != vehicleType {
			continue
		}
		out = append(out, a)
	}
	return out, nil
}

func (f *fakeRepo) CreateAd(context.Context, *entity.BoardAd) error { return nil }
func (f *fakeRepo) ListAds(context.Context, entity.BoardFilter) ([]*entity.BoardAd, error) {
	return f.ads, nil
}
func (f *fakeRepo) GetAd(context.Context, uuid.UUID) (*entity.BoardAd, error) { return nil, nil }
func (f *fakeRepo) ListAdsSince(_ context.Context, since time.Time, limit int) ([]*entity.BoardAd, error) {
	var out []*entity.BoardAd
	for _, a := range f.ads {
		if a.CreatedAt.After(since) && len(out) < limit {
			c := *a
			out = append(out, &c)
		}
	}
	return out, nil
}
func (f *fakeRepo) HideRepeats(context.Context) (int, error) { return 0, nil }
func (f *fakeRepo) AddAdPart(_ context.Context, a *entity.BoardAd) (bool, error) {
	for _, b := range f.ads {
		if b.OriginalText == a.OriginalText {
			return false, nil
		}
	}
	f.ads = append(f.ads, a)
	return true, nil
}
func (f *fakeRepo) UpdateAdParsed(_ context.Context, a *entity.BoardAd) error {
	for i := range f.ads {
		if f.ads[i].ID == a.ID {
			f.ads[i] = a
			f.updated++
		}
	}
	return nil
}
func (f *fakeRepo) DeleteOlderThan(context.Context, time.Time) (int64, error) { return 0, nil }
func (f *fakeRepo) ListChannels(context.Context, bool) ([]*entity.BoardChannel, error) {
	return nil, nil
}
func (f *fakeRepo) AddChannel(context.Context, string, string) (*entity.BoardChannel, error) {
	return nil, nil
}
func (f *fakeRepo) SetChannelActive(context.Context, uuid.UUID, bool) error { return nil }
func (f *fakeRepo) DeleteChannel(context.Context, uuid.UUID) error          { return nil }

func ad(from, to, price string) *entity.BoardAd {
	return &entity.BoardAd{
		ID: uuid.New(), Kind: entity.BoardKindCargo,
		FromRegion: from, ToRegion: to, PriceText: price,
		VehicleType: "open", CreatedAt: time.Now().Add(-2 * time.Hour),
	}
}

func TestRouteScenario(t *testing.T) {
	repo := &fakeRepo{ads: []*entity.BoardAd{
		ad("Ташкент", "Бухара", "1000$"),
		ad("Ташкент", "Самарканд", "700$"),
		ad("Самарканд", "Бухара", "900$"),
		ad("Ташкент", "Самарканд", "300$"), // хуже — не должен попасть в лучший
		ad("Самарканд", "Навои", "200$"),
		ad("Навои", "Бухара", "250$"),
		ad("Ташкент", "Москва", "4000$"),      // вне коридора
		ad("Ташкент", "Бухара", "договорная"), // цена не распознана
	}}
	uc := New(repo)

	res, err := uc.FindRoutes(context.Background(), RouteParams{
		From: "Ташкент", To: "Бухара", VehicleType: "open",
	})
	if err != nil {
		t.Fatal(err)
	}

	fmt.Printf("Прямая дорога %s → %s: %.0f км, лучший прямой груз $%.0f, просмотрено %d\n\n",
		res.From, res.To, res.DirectKm, res.BestDirect.TotalUSD, res.Scanned)
	for i, o := range res.Options {
		path := o.Legs[0].Ad.FromRegion
		prices := ""
		for _, l := range o.Legs {
			path += " → " + l.Ad.ToRegion
			prices += fmt.Sprintf(" %s", l.Ad.PriceText)
		}
		fmt.Printf("%d. $%-6.0f %-38s цены:%-22s %4.0f км (крюк +%.0f) выгода %+.0f  all_priced=%v\n",
			i+1, o.TotalUSD, path, prices, o.TotalKm, o.DetourKm, o.GainUSD, o.AllPriced)
	}

	best := res.Options[0]
	if len(best.Legs) != 2 {
		t.Fatalf("лучший вариант должен быть цепочкой из 2 плеч, получили %d", len(best.Legs))
	}
	if best.Legs[0].Ad.ToRegion != "Самарканд" {
		t.Fatalf("ожидали заезд через Самарканд, получили %s", best.Legs[0].Ad.ToRegion)
	}
	if best.TotalUSD != 1600 {
		t.Fatalf("ожидали $1600, получили $%.0f", best.TotalUSD)
	}
	if best.GainUSD != 600 {
		t.Fatalf("ожидали выгоду $600, получили $%.0f", best.GainUSD)
	}
}

func TestCorridorKeepsDetourSane(t *testing.T) {
	regs := corridorRegions("Ташкент", "Бухара", 400)
	has := func(r string) bool {
		for _, x := range regs {
			if x == r {
				return true
			}
		}
		return false
	}
	fmt.Printf("\nКоридор Ташкент→Бухара (крюк ≤400 км), %d областей: %v\n", len(regs), regs)
	if !has("Самарканд") || !has("Навои") {
		t.Fatal("Самарканд и Навои обязаны быть в коридоре")
	}
	if has("Москва") || has("Андижан") {
		t.Fatal("далёкие области не должны попадать в коридор")
	}
}

func TestPriceParsing(t *testing.T) {
	cases := []struct {
		in   string
		want float64
		cur  Currency
	}{
		{"750$", 750, CurrencyUSD},
		{"1 200 usd", 1200, CurrencyUSD},
		{"5 млн сум", 5e6, CurrencyUZS},
		{"12.600.000 сум", 12600000, CurrencyUZS},
		{"договорная", 0, ""},
		{"8.500", 0, ""},
		{"90 000 руб", 90000, CurrencyRUB},
	}
	for _, c := range cases {
		p := ParsePrice(c.in)
		if p.Amount != c.want || p.Currency != c.cur {
			t.Errorf("%-16q → %.0f %s, ожидали %.0f %s", c.in, p.Amount, p.Currency, c.want, c.cur)
			continue
		}
		fmt.Printf("%-16q → %12.0f %-4s  = $%.0f\n", c.in, p.Amount, p.Currency, p.USD())
	}
}
