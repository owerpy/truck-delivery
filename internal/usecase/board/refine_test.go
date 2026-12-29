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
	if n := r.Run(context.Background()); n != 4 { // в последнем – только страны
		t.Fatalf("исправлено %d, ждали 4", n)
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
	if n := r.Run(context.Background()); n != 1 || f.updated != 5 || f.ads[4].FromRegion != "Кашкадарья" {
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

// Один пост с двумя грузами и машиной – три объявления, у каждого свой телефон.
func TestRefinerSplits(t *testing.T) {
	msg := int64(7)
	kg := 23000.0
	f := &fakeRepo{ads: []*entity.BoardAd{{ID: uuid.New(), Kind: "cargo", FromRegion: "Самарская обл.", ToRegion: "Ташкент", CargoDesc: "пиломатериалы", WeightKg: &kg,
		ContactPhone: "+998903333333", SourceChannel: "@kanal", SourceMsgID: &msg, SourceLink: "https://t.me/kanal/7", CreatedAt: time.Now().Add(-time.Hour),
		OriginalText: "Оренбург - Китоб\nТент/Реф\nЮк: кепак\n22 тонна\n901111111\n\nСамара - Ташкент\nСрочно 23 T\n903333333\n\nQo'qondan Termizga\nref bor yuk olamiz\n905555555"}}}
	r := NewRefiner(f, func(err error) { t.Error(err) })
	if n := r.Run(context.Background()); n != 3 || len(f.ads) != 3 {
		t.Fatalf("исправлено %d, объявлений %d", n, len(f.ads))
	}
	a, b, c := f.ads[0], f.ads[1], f.ads[2]
	if c.Kind != entity.BoardKindTruck || c.FromRegion != "Фергана" || c.ToRegion != "Сурхандарья" || c.ContactPhone != "+998905555555" || c.VehicleType != "refrigerator" {
		t.Errorf("машина: %+v", c)
	}
	if a.FromRegion != "Оренбургская обл." || a.ToRegion != "Кашкадарья" || a.CargoDesc != "Отруби" || *a.WeightKg != 22000 || a.ContactPhone != "+998901111111" || a.VehicleType != "closed" {
		t.Errorf("первый: %+v", a)
	}
	if b.FromRegion != "Самарская обл." || b.ToRegion != "Ташкент" || b.ContactPhone != "+998903333333" || b.CargoDesc != "" || b.SourceMsgID != nil || b.SourceLink != a.SourceLink || !b.CreatedAt.Equal(a.CreatedAt) {
		t.Errorf("второй: %+v", b)
	}
	if n := NewRefiner(f, func(err error) { t.Error(err) }).Run(context.Background()); n != 0 || len(f.ads) != 3 {
		t.Errorf("второй проход: %d, объявлений %d", n, len(f.ads))
	}
}

func TestRefineOffer(t *testing.T) {
	a := &entity.BoardAd{Kind: "cargo", FromRegion: "Ташкент", ToRegion: "Самарканд", OriginalText: "Toshkentdan Samarqandga\n20tonnali ref bor yuk olamiz"}
	if !refine(a) || a.Kind != entity.BoardKindTruck {
		t.Errorf("свободная машина осталась грузом: %+v", a)
	}
}

// Вес в объявлении водителя – сколько берёт машина: по нему и выбираем Исузу.
func TestRefineOfferCapacity(t *testing.T) {
	a := &entity.BoardAd{Kind: "truck", FromRegion: "Ташкент", OriginalText: "Toshkentdan vodiy tomonga bo'sh Isuzu bor 7 tonnali"}
	refine(a)
	if a.VehicleType != "isuzu_10" || weight(a.WeightKg) != 7000 || a.ToRegion != "Ферганская долина" {
		t.Errorf("машина: %s, %g, куда %s", a.VehicleType, weight(a.WeightKg), a.ToRegion)
	}
	if refine(a) {
		t.Error("второй проход снова что-то исправил")
	}
}
