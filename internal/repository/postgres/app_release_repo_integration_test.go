//go:build integration

package postgres

import (
	"context"
	"errors"
	"fmt"
	"math/rand"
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
	add("android", 11, false, "")                        // без ссылки не предлагаем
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

func TestAppUsage(t *testing.T) {
	db := testDB(t)
	ctx := context.Background()
	users, r := NewUserRepo(db), NewAppReleaseRepo(db)
	before, err := r.Usage(ctx, 30)
	if err != nil {
		t.Fatal(err)
	}
	n := rand.Int63n(999_000)
	add := func(k int64, role string, visits ...entity.Visit) uuid.UUID {
		t.Helper()
		id := uuid.New()
		if _, err := db.Pool.Exec(ctx, `INSERT INTO users(id, phone, full_name, role, status) VALUES ($1, $2, 'Тест', $3::user_role, 'active')`,
			id, fmt.Sprintf("+998710%06d", n+k), role); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _, _ = db.Pool.Exec(ctx, `DELETE FROM users WHERE id = $1`, id) })
		for _, v := range visits {
			if err := users.TouchLastSeen(ctx, id, v); err != nil {
				t.Fatal(err)
			}
		}
		return id
	}
	v5 := entity.Visit{Source: "app", Platform: "android", Version: "9.9.5", Build: 99905}
	v7 := entity.Visit{Source: "app", Platform: "android", Version: "9.9.7", Build: 99907}
	old, tma := entity.Visit{Source: "app"}, entity.Visit{Source: "tma"}
	add(1, "driver", v5, v7)     // обновился: считаем на новой
	add(2, "customer", v7, old)  // запрос без версии её не стирает
	add(3, "driver", v5, tma)    // и приложение, и мини-апп
	add(4, "driver", old)        // старая сборка
	add(5, "driver", tma)        // только мини-апп
	add(6, "admin", v7)          // сотрудник панели не в счёт
	away := add(7, "driver", v7) // давно не заходил
	if _, err := db.Pool.Exec(ctx, `UPDATE users SET last_seen_at = NOW() - INTERVAL '40 days', app_version_at = NOW() - INTERVAL '40 days' WHERE id = $1`, away); err != nil {
		t.Fatal(err)
	}
	u, err := r.Usage(ctx, 30)
	if err != nil {
		t.Fatal(err)
	}
	if u.People-before.People != 4 || u.TMAOnly-before.TMAOnly != 1 {
		t.Errorf("людей %d, только мини-апп %d", u.People-before.People, u.TMAOnly-before.TMAOnly)
	}
	got := map[string][2]int{}
	for _, x := range u.Rows {
		got[x.Version] = [2]int{x.People, x.Drivers}
	}
	if got["9.9.7"] != [2]int{2, 1} || got["9.9.5"] != [2]int{1, 1} || got[""][0] < 1 {
		t.Errorf("по версиям: %v", got)
	}
}
