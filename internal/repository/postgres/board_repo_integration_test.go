//go:build integration

package postgres

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/truck-delivery/platform/internal/domain/entity"
)

func TestBoardPartsAndRepeats(t *testing.T) {
	db := testDB(t)
	ctx := context.Background()
	if _, err := db.Pool.Exec(ctx, `DELETE FROM board_ads`); err != nil {
		t.Fatal(err)
	}
	r := NewBoardRepo(db)
	now := time.Now().UTC().Truncate(time.Second)
	n := int64(0)
	mk := func(phone, cargo string, kg float64, ago time.Duration) *entity.BoardAd {
		n++
		id := n
		a := &entity.BoardAd{ID: uuid.New(), Kind: "cargo", FromRegion: "Ташкент", ToRegion: "Бухара", FromCountry: "UZ", ToCountry: "UZ", CargoDesc: cargo,
			ContactPhone: phone, OriginalText: uuid.NewString(), SourceChannel: "@k", SourceMsgID: &id, CreatedAt: now.Add(-ago)}
		if kg > 0 {
			a.WeightKg = &kg
		}
		if err := r.CreateAd(ctx, a); err != nil {
			t.Fatal(err)
		}
		return a
	}
	old := mk("+998901", "Шифер", 20000, 3*time.Hour)
	poor := mk("+998901", "", 0, 2*time.Hour) // повтор без подробностей
	fresh := mk("+998901", "Шифер", 20000, time.Hour)
	other := mk("+998901", "Лук", 20000, 4*time.Hour)   // другой груз того же человека
	rich := mk("+998902", "Цемент", 10000, 2*time.Hour) // подробнее, чем новый
	vague := mk("+998902", "", 0, time.Hour)            //
	noPhone1, noPhone2 := mk("", "Рис", 0, 2*time.Hour), mk("", "Рис", 0, time.Hour)
	if k, err := r.HideRepeats(ctx); err != nil || k != 2 {
		t.Fatalf("спрятано %d %v, ждали 2", k, err)
	}
	for a, want := range map[*entity.BoardAd]string{old: "repeat", poor: "repeat", fresh: "cargo", other: "cargo", rich: "cargo", vague: "cargo", noPhone1: "cargo", noPhone2: "cargo"} {
		if got, err := r.GetAd(ctx, a.ID); err != nil || got.Kind != want {
			t.Errorf("%s %s: %v %v, ждали %s", a.ContactPhone, a.CargoDesc, got, err, want)
		}
	}
	if k, _ := r.HideRepeats(ctx); k != 0 {
		t.Errorf("второй раз спрятано %d", k)
	}

	part := *fresh
	part.ID, part.OriginalText, part.ToRegion = uuid.New(), "второй груз поста", "Навои"
	if ok, err := r.AddAdPart(ctx, &part); err != nil || !ok {
		t.Fatalf("второй груз: %v %v", ok, err)
	}
	part.ID = uuid.New()
	if ok, err := r.AddAdPart(ctx, &part); err != nil || ok {
		t.Errorf("второй груз добавился дважды: %v %v", ok, err)
	}

	kg := 7000.0
	fresh.Kind, fresh.CargoDesc, fresh.WeightKg, fresh.PriceText, fresh.ContactPhone, fresh.ToRegion = "truck", "Рис", &kg, "300 сум/кг", "+998909", "Навои"
	if err := r.UpdateAdParsed(ctx, fresh); err != nil {
		t.Fatal(err)
	}
	if a, _ := r.GetAd(ctx, fresh.ID); a.Kind != "truck" || a.CargoDesc != "Рис" || *a.WeightKg != kg || a.PriceText != "300 сум/кг" || a.ContactPhone != "+998909" || a.ToRegion != "Навои" {
		t.Errorf("правка: %+v", a)
	}
}
