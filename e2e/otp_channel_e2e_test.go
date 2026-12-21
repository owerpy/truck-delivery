//go:build e2e

// Канал кода входа на живом сервере (в режиме разработки SMS уходят в
// заглушку, код берём из базы):
//   - номер связан с ботом → код в Telegram;
//   - тот же человек сразу просит SMS → код по SMS без ожидания, в Telegram ничего;
//   - ещё одно SMS сразу → 429 с паузой; номер без Telegram → SMS и вход.
package e2e

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestOTPChannels(t *testing.T) {
	base, dsn := os.Getenv("E2E_BASE"), os.Getenv("TEST_DATABASE_URL")
	if base == "" || dsn == "" {
		t.Skip("нужны E2E_BASE и TEST_DATABASE_URL")
	}
	tg := &fakeTG{}
	srv := &http.Server{Addr: "127.0.0.1:18999", Handler: tg}
	go func() { _ = srv.ListenAndServe() }()
	defer srv.Close()

	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	post := func(body map[string]any) (int, map[string]any, http.Header) {
		t.Helper()
		b, _ := json.Marshal(body)
		resp, err := http.Post(base+"/auth/send-otp", "application/json", bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(resp.Body)
		var m map[string]any
		_ = json.Unmarshal(raw, &m)
		return resp.StatusCode, m, resp.Header
	}
	channelOf := func(m map[string]any) string {
		d, _ := m["data"].(map[string]any)
		s, _ := d["channel"].(string)
		return s
	}
	lastCode := func(phone, channel string) string {
		t.Helper()
		var code, ch string
		if err := pool.QueryRow(ctx, `SELECT code, channel::text FROM otps WHERE phone=$1
			ORDER BY created_at DESC LIMIT 1`, phone).Scan(&code, &ch); err != nil {
			t.Fatalf("код в базе для %s: %v", phone, err)
		}
		if ch != channel {
			t.Fatalf("канал в базе: ждали %s, получили %s", channel, ch)
		}
		return code
	}
	newPhone := func() string { return fmt.Sprintf("+99877%07d", rand.Int63n(10_000_000)) }

	// 1. Номер связан с ботом — код уходит в Telegram.
	withTG := newPhone()
	tgID := 8_000_000_000 + time.Now().UnixNano()%1_000_000
	if _, err := pool.Exec(ctx, `INSERT INTO telegram_contacts (telegram_id, phone) VALUES ($1,$2)
		ON CONFLICT (telegram_id) DO UPDATE SET phone=EXCLUDED.phone, updated_at=NOW()`, tgID, withTG); err != nil {
		t.Fatal(err)
	}
	st, m, _ := post(map[string]any{"phone": withTG, "role": "customer"})
	if st != 200 || channelOf(m) != "telegram" {
		t.Fatalf("номер с ботом: ждали 200 telegram, получили %d %v", st, m)
	}
	code := lastCode(withTG, "telegram")
	tg.wait(t, tgID, code)

	// 2. Telegram под рукой нет — человек сразу просит SMS: у канала своя
	// пауза, поэтому код уходит по SMS без ожидания, в Telegram — ничего.
	st, m, _ = post(map[string]any{"phone": withTG, "role": "customer", "channel": "sms"})
	if st != 200 || channelOf(m) != "sms" {
		t.Fatalf("выбор SMS после Telegram: ждали 200 sms, получили %d %v", st, m)
	}
	if smsCode := lastCode(withTG, "sms"); smsCode == "" {
		t.Fatal("пустой код по SMS")
	}
	time.Sleep(300 * time.Millisecond)
	tg.mu.Lock()
	n := 0
	for _, msg := range tg.msgs {
		if msg.ChatID == tgID {
			n++
		}
	}
	tg.mu.Unlock()
	if n != 1 {
		t.Fatalf("при выборе SMS в Telegram ничего не должно уходить: сообщений боту %d", n)
	}

	// 3. Ещё одно SMS сразу — пауза между запросами в один канал.
	st, m, h := post(map[string]any{"phone": withTG, "role": "customer", "channel": "sms"})
	if st != http.StatusTooManyRequests || m["code"] != "rate_limited" || m["reason"] != "cooldown" {
		t.Fatalf("повтор сразу: ждали 429 cooldown, получили %d %v", st, m)
	}
	if ra, _ := m["retry_after"].(float64); ra < 1 || ra > 60 || h.Get("Retry-After") == "" {
		t.Fatalf("retry_after и заголовок Retry-After: %v %q", m["retry_after"], h.Get("Retry-After"))
	}

	// 4. Номер без Telegram — SMS, и по коду из него можно войти.
	noTG := newPhone()
	st, m, _ = post(map[string]any{"phone": noTG, "role": "customer"})
	if st != 200 || channelOf(m) != "sms" {
		t.Fatalf("номер без бота: ждали 200 sms, получили %d %v", st, m)
	}
	code = lastCode(noTG, "sms")
	b, _ := json.Marshal(map[string]any{"phone": noTG, "code": code, "role": "customer"})
	resp, err := http.Post(base+"/auth/verify-otp", "application/json", bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("вход по коду из SMS: %d", resp.StatusCode)
	}
}
