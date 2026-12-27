package board

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/truck-delivery/platform/internal/domain/entity"
)

func TestRefiner(t *testing.T) {
	mk := func(from, to, vehicle, text string, ago time.Duration) *entity.BoardAd {
		return &entity.BoardAd{ID: uuid.New(), Kind: "cargo", FromRegion: from, ToRegion: to, VehicleType: vehicle, OriginalText: text, CreatedAt: time.Now().Add(-ago)}
	}
	f := &fakeRepo{ads: []*entity.BoardAd{
		mk("To‘raqo‘rg‘on", "Самарканд", "", "To‘raqo‘rg‘ondan Shahrisabzga yuk bor", 3*time.Hour),
		mk("Ташкент", "Бухара", "open", "Toshkentdan Buxoroga, samosval kerak", 2*time.Hour),
		mk("Бухара", "Ташкентская область", "open", "Buxoro → Shahrisabz\n\nTentofka\n\n💰 4 mln", 90*time.Minute),
		mk("Ташкент", "Москва", "closed", "Toshkentdan Moskvaga tent", time.Hour),
	}}
	r := NewRefiner(f, func(err error) { t.Error(err) })
	if n := r.Run(context.Background()); n != 3 {
		t.Fatalf("исправлено %d, ждали 3", n)
	}
	if a := f.ads[0]; a.FromRegion != "Наманган" || a.ToRegion != "Кашкадарья" || a.FromCountry != "UZ" || a.ToCountry != "UZ" {
		t.Errorf("маршрут: %+v", a)
	}
	if f.ads[1].VehicleType != "samosval" || f.ads[2].VehicleType != "closed" || f.ads[2].ToRegion != "Кашкадарья" || f.ads[3].ToRegion != "Москва" {
		t.Errorf("кузов или зарубежье: %+v %+v", f.ads[1], f.ads[2])
	}
	if n := r.Run(context.Background()); n != 0 {
		t.Errorf("второй проход снова что-то исправил: %d", n)
	}
	// новое объявление подхватываем, старые заново не переписываем
	f.ads = append(f.ads, mk("Навои", "Ташкент", "", "Qarshidan Toshkentga", 0))
	if n := r.Run(context.Background()); n != 1 || f.updated != 4 || f.ads[4].FromRegion != "Кашкадарья" {
		t.Errorf("новое: n=%d updated=%d %+v", n, f.updated, f.ads[4])
	}
}

// Больше одной порции – проходим все.
func TestRefinerPages(t *testing.T) {
	f := &fakeRepo{}
	for i := 0; i < refineLimit*2+5; i++ {
		f.ads = append(f.ads, &entity.BoardAd{ID: uuid.New(), FromRegion: "Chortoq", ToRegion: "Ташкент", OriginalText: "Chortoqdan Toshkentga",
			CreatedAt: time.Now().Add(-10*time.Hour + time.Duration(i)*time.Second)})
	}
	if n := NewRefiner(f, func(err error) { t.Error(err) }).Run(context.Background()); n != len(f.ads) {
		t.Errorf("исправлено %d из %d", n, len(f.ads))
	}
}
