//go:build integration

package postgres

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/truck-delivery/platform/internal/domain/entity"
)

func TestAppReleaseRepo(t *testing.T) {
	db := testDB(t)
	ctx := context.Background()
	r := NewAppReleaseRepo(db)
	clean := func() { _, _ = db.Pool.Exec(ctx, `DELETE FROM app_releases`) }
	clean()
	defer clean()
	add := func(platform string, build int, required bool, file string) *entity.AppRelease {
		t.Helper()
		a := &entity.AppRelease{ID: uuid.New(), Platform: platform, Version: "1.0.0", BuildNumber: build, FileURL: file, Notes: "ру", NotesUz: "uz", IsPublished: true}
		if err := r.Create(ctx, a); err != nil {
			t.Fatal(err)
		}
		if required {
			if _, err := r.SetFlags(ctx, a.ID, true, true); err != nil {
				t.Fatal(err)
			}
		}
		return a
	}
	latest := func(want int) {
		t.Helper()
		a, err := r.Latest(ctx, "android")
		if want == 0 {
			if !errors.Is(err, pgx.ErrNoRows) {
				t.Fatalf("ждали пусто: %v %v", a, err)
			}
			return
		}
		if err != nil || a.BuildNumber != want || a.NotesUz != "uz" {
			t.Fatalf("последняя: %+v %v, ждали %d", a, err, want)
		}
	}
	need := func(build int, want bool) {
		t.Helper()
		if ok, err := r.RequiredAfter(ctx, "android", build); err != nil || ok != want {
			t.Fatalf("обязательная после %d: %v %v", build, ok, err)
		}
	}
	latest(0)
	add("ios", 50, true, "https://a.uz/i")
	latest(0)
	need(1, false)
	must := add("android", 5, true, "https://a.uz/5")
	last := add("android", 10, false, "https://a.uz/10") // 10 > 9: сравниваем числа, а не строки
	add("android", 11, false, "")                         // без ссылки не предлагаем
	latest(10)
	need(4, true)
	need(5, false)
	if err := r.Create(ctx, &entity.AppRelease{ID: uuid.New(), Platform: "android", Version: "1", BuildNumber: 10}); err == nil {
		t.Fatal("вторая запись на ту же сборку")
	}
	if _, err := r.SetFlags(ctx, must.ID, false, true); err != nil { // скрытая ничего не требует
		t.Fatal(err)
	}
	need(4, false)
	if _, err := r.SetFlags(ctx, last.ID, false, false); err != nil {
		t.Fatal(err)
	}
	latest(0)
	if _, err := r.SetFlags(ctx, uuid.New(), true, true); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("нет такой версии: %v", err)
	}
	if l, err := r.List(ctx); err != nil || len(l) != 4 {
		t.Fatalf("список: %d %v", len(l), err)
	}
}
