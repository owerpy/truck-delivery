//go:build integration

package postgres

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestBroadcastRepo(t *testing.T) {
	db := testDB(t)
	ctx := context.Background()
	r := NewBroadcastRepo(db)
	exec := func(q string, a ...any) {
		t.Helper()
		if _, err := db.Pool.Exec(ctx, q, a...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`DELETE FROM broadcasts`)
	tag := uuid.NewString()[:8]
	tgBase := time.Now().UnixNano() % 1_000_000_000_000
	i := 0
	user := func(role, token string, tg int64, seen string) uuid.UUID {
		i++
		id := uuid.New()
		var tgv any
		if tg != 0 {
			tgv = tg
		}
		exec(`INSERT INTO users (id, phone, full_name, role, status, fcm_token, telegram_id, last_seen_at)
			VALUES ($1, $2, 'Рассылка', $3, 'active', $4, $5, NOW() - $6::interval)`, id, "+9"+tag+string(rune('a'+i)), role, token, tgv, seen)
		return id
	}
	one := "one-" + tag
	for n := 0; n < 4; n++ {
		user("driver", one, 0, "30 days") // много водителей с одного телефона
	}
	last := user("driver", one, 0, "20 days")
	user("driver", "fresh-"+tag, 0, "1 day")    // заходил вчера
	user("driver", "shared-"+tag, 0, "40 days") // водитель давно не был,
	user("customer", "shared-"+tag, 0, "1 day") // но с этого телефона заходили заказчиком
	both := user("driver", "both-"+tag, tgBase+1, "30 days")
	user("driver", "", tgBase+1, "30 days") // тот же Telegram, что у телефона выше
	only := user("driver", "", tgBase+2, "1 day")
	muted := user("driver", "muted-"+tag, 0, "30 days")
	exec(`INSERT INTO user_engagement (user_id, board_alerts) VALUES ($1, FALSE)`, muted)
	user("customer", "cust-"+tag, tgBase+3, "30 days")

	if ok, err := r.Schedule(ctx, "uz {города}", "ru {города}", time.Now().Add(-time.Minute), last); !ok || err != nil {
		t.Fatal(ok, err)
	}
	if ok, err := r.Schedule(ctx, "uz", "ru", time.Now(), last); ok || err != nil {
		t.Fatalf("вторую не ставим: %v %v", ok, err)
	}
	b, err := r.Due(ctx, time.Now())
	if err != nil || b == nil {
		t.Fatal(b, err)
	}
	if ok, err := r.Begin(ctx, b.ID, "uz", "ru", 68); !ok || err != nil {
		t.Fatal(ok, err)
	}
	if ok, _ := r.Begin(ctx, b.ID, "uz", "ru", 68); ok {
		t.Fatal("второй раз не начинаем")
	}
	if ok, _ := r.Cancel(ctx, b.ID); ok {
		t.Fatal("идущую не отменить")
	}
	mine := map[uuid.UUID]string{}
	for {
		x, err := r.Next(ctx, b.ID)
		if err != nil {
			t.Fatal(err)
		}
		if x == nil {
			break
		}
		if _, dup := mine[x.UserID]; dup && x.Channel != "tg" {
			t.Fatal("адресат дважды")
		}
		mine[x.UserID] += x.Channel + " "
		st := "sent"
		if x.Token == "both-"+tag && x.Channel == "push" {
			st = "gone" // приложение удалено
		}
		if err := r.Mark(ctx, b.ID, x, st); err != nil {
			t.Fatal(err)
		}
	}
	n := 0
	rows, _ := db.Pool.Query(ctx, `SELECT u.id FROM broadcast_recipients x JOIN users u ON u.id = x.user_id WHERE x.broadcast_id = $1 AND u.phone LIKE $2`, b.ID, "+9"+tag+"%")
	for rows.Next() {
		n++
	}
	rows.Close()
	if mine[last] != "push " || mine[both] != "push tg " || mine[only] != "tg " || n != 4 {
		t.Fatalf("адресаты: %q %q %q, всего %d", mine[last], mine[both], mine[only], n)
	}
	var tok string
	_ = db.Pool.QueryRow(ctx, `SELECT fcm_token FROM users WHERE id = $1`, both).Scan(&tok)
	if tok != "" {
		t.Fatal("мёртвый телефон надо забыть")
	}
	exec(`UPDATE users SET last_seen_at = NOW() + INTERVAL '1 minute' WHERE id = $1`, last)
	if err := r.Finish(ctx, b.ID, "done"); err != nil {
		t.Fatal(err)
	}
	list, err := r.List(ctx)
	if err != nil || len(list) != 1 || list[0].Status != "done" || list[0].Returned != 1 || list[0].Gone != 1 || list[0].Loads != 68 {
		t.Fatalf("%+v %v", list, err)
	}
	if b, _ := r.Due(ctx, time.Now()); b != nil {
		t.Fatal("закончилась")
	}
	exec(`DELETE FROM users WHERE phone LIKE $1`, "+9"+tag+"%")
}
