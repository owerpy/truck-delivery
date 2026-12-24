//go:build e2e

// Вход, когда SMS не работают (сервер запущен с SMS_PROVIDER=off и
// TELEGRAM_BOT_USERNAME=e2e_bot), на живом сервере с подставным Telegram:
//   - номер связан с ботом → код сразу уходит в Telegram, приложению об этом сказано;
//   - номер не связан → ссылка на бота; человек открывает её, делится номером,
//     бот присылает код, по нему можно войти;
//   - номер в Telegram другой → кода нет, бот объясняет, какой номер ввести;
//   - номер записан по-разному (пробелы) → считается тем же номером.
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
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// liveTG — подставной Telegram, который ещё и доставляет боту сообщения людей.
type liveMsg struct {
	ChatID int64  `json:"chat_id"`
	Text   string `json:"text"`
	Raw    string `json:"-"` // запрос целиком: по нему видно, какие кнопки показал бот
}

type liveTG struct {
	mu      sync.Mutex
	msgs    []liveMsg
	updates []map[string]any
	nextID  int64
}

func (f *liveTG) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	if strings.HasSuffix(r.URL.Path, "/getUpdates") {
		var req struct {
			Offset int64 `json:"offset"`
		}
		_ = json.Unmarshal(body, &req)
		time.Sleep(150 * time.Millisecond)
		f.mu.Lock()
		out := []map[string]any{}
		for _, u := range f.updates {
			if u["update_id"].(int64) >= req.Offset {
				out = append(out, u)
			}
		}
		f.mu.Unlock()
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "result": out})
		return
	}
	var m liveMsg
	_ = json.Unmarshal(body, &m)
	m.Raw = string(body)
	f.mu.Lock()
	f.msgs = append(f.msgs, m)
	f.mu.Unlock()
	_, _ = w.Write([]byte(`{"ok":true,"result":{}}`))
}

// say — человек написал боту (text) или поделился контактом (contact != nil).
func (f *liveTG) say(from int64, text string, contact map[string]any) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.nextID++
	msg := map[string]any{"from": map[string]any{"id": from}, "chat": map[string]any{"id": from}}
	if text != "" {
		msg["text"] = text
	}
	if contact != nil {
		msg["contact"] = contact
	}
	f.updates = append(f.updates, map[string]any{"update_id": f.nextID, "message": msg})
}

func (f *liveTG) wait(t *testing.T, chat int64, substr string) liveMsg {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second) // бот переподключается раз в 3 секунды
	for time.Now().Before(deadline) {
		f.mu.Lock()
		for i := len(f.msgs) - 1; i >= 0; i-- {
			if f.msgs[i].ChatID == chat && strings.Contains(f.msgs[i].Text, substr) {
				m := f.msgs[i]
				f.mu.Unlock()
				return m
			}
		}
		f.mu.Unlock()
		time.Sleep(100 * time.Millisecond)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	t.Fatalf("в чат %d не пришло сообщение с «%s». Пришло всего: %d", chat, substr, len(f.msgs))
	return liveMsg{}
}

func (f *liveTG) count(chat int64) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, m := range f.msgs {
		if m.ChatID == chat {
			n++
		}
	}
	return n
}

func TestOTPTelegramWhenSMSDown(t *testing.T) {
	base, dsn := os.Getenv("E2E_BASE"), os.Getenv("TEST_DATABASE_URL")
	if base == "" || dsn == "" || os.Getenv("E2E_SMS_OFF") != "1" {
		t.Skip("нужны E2E_BASE, TEST_DATABASE_URL и сервер с SMS_PROVIDER=off (E2E_SMS_OFF=1)")
	}
	// Номера сообщений растут от запуска к запуску: бот помнит, до какого дочитал,
	// и сообщение с меньшим номером счёл бы уже обработанным.
	tg := &liveTG{nextID: time.Now().UnixMicro()}
	srv := &http.Server{Addr: "127.0.0.1:18999", Handler: tg}
	go func() { _ = srv.ListenAndServe() }()
	defer srv.Close()

	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	call := func(path string, body map[string]any) (int, map[string]any) {
		t.Helper()
		b, _ := json.Marshal(body)
		resp, err := http.Post(base+path, "application/json", bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(resp.Body)
		var m map[string]any
		_ = json.Unmarshal(raw, &m)
		return resp.StatusCode, m
	}
	data := func(m map[string]any) map[string]any { d, _ := m["data"].(map[string]any); return d }
	digits := func() string { return fmt.Sprintf("99877%07d", rand.Int63n(10_000_000)) }
	spaced := func(d string) string { return "+" + d[:3] + " " + d[3:5] + " " + d[5:8] + " " + d[8:10] + " " + d[10:] }
	newChat := func() int64 { return 8_100_000_000 + rand.Int63n(900_000_000) }
	link := func(chat int64, phone string) {
		t.Helper()
		if _, err := pool.Exec(ctx, `INSERT INTO telegram_contacts (telegram_id, phone) VALUES ($1,$2)
			ON CONFLICT (telegram_id) DO UPDATE SET phone=EXCLUDED.phone, updated_at=NOW()`, chat, phone); err != nil {
			t.Fatal(err)
		}
	}
	six := regexp.MustCompile(`\b\d{6}\b`)
	login := func(phone, code string) int {
		t.Helper()
		st, _ := call("/auth/verify-otp", map[string]any{"phone": phone, "code": code, "role": "customer"})
		return st
	}
	tokenOf := func(m map[string]any) string {
		t.Helper()
		l, _ := m["bot_link"].(string)
		const pre = "https://t.me/e2e_bot?start=login_"
		if !strings.HasPrefix(l, pre) || len(l) <= len(pre) {
			t.Fatalf("ждали ссылку на бота с меткой, получили %q (%v)", l, m)
		}
		return strings.TrimPrefix(l, "https://t.me/e2e_bot?start=")
	}

	// 1. Номер связан с ботом, человек просит SMS, SMS не работают — код в Telegram.
	//    В приложении номер набран с пробелами, у бота он без них: это один номер.
	d1, chat1 := digits(), newChat()
	link(chat1, "+"+d1)
	st, m := call("/auth/send-otp", map[string]any{"phone": spaced(d1), "role": "customer", "channel": "sms"})
	if st != 200 || data(m)["channel"] != "telegram" || data(m)["sms_failed"] != true {
		t.Fatalf("связанный номер при сбое SMS: ждали 200 telegram sms_failed, получили %d %v", st, m)
	}
	code := six.FindString(tg.wait(t, chat1, "код для входа").Text)
	if st := login(spaced(d1), code); st != 200 {
		t.Fatalf("вход по коду из Telegram: %d", st)
	}

	// 2. Номер не связан — ссылка на бота; человек открывает её и делится номером.
	d2, chat2 := digits(), newChat()
	st, m = call("/auth/send-otp", map[string]any{"phone": "+" + d2, "role": "customer"})
	if st != http.StatusServiceUnavailable || m["code"] != "sms_unavailable" || m["telegram"] != "link_required" || m["bot_username"] != "e2e_bot" {
		t.Fatalf("несвязанный номер: ждали 503 sms_unavailable со ссылкой, получили %d %v", st, m)
	}
	if e, _ := m["error"].(string); !strings.Contains(e, "@e2e_bot") || !strings.Contains(e, "совпадать") {
		t.Fatalf("текст для старых версий должен называть бота и условие про номер: %q", e)
	}
	start := tokenOf(m)
	tg.say(chat2, "/start "+start, nil)
	ask := tg.wait(t, chat2, "поделитесь номером")
	if !strings.Contains(ask.Raw, "request_contact") || !strings.Contains(ask.Text, d2[len(d2)-2:]) || strings.Contains(ask.Text, d2[5:10]) {
		t.Fatalf("бот просит номер кнопкой и напоминает введённый без середины: %+v", ask)
	}
	tg.say(chat2, "", map[string]any{"phone_number": d2, "user_id": chat2})
	got := tg.wait(t, chat2, "Номер подтверждён")
	if code = six.FindString(got.Text); code == "" || !strings.Contains(got.Raw, "remove_keyboard") {
		t.Fatalf("бот присылает код и убирает кнопку: %+v", got)
	}
	if st := login("+"+d2, code); st != 200 {
		t.Fatalf("вход по коду, который бот прислал после привязки: %d", st)
	}
	var linked int
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM telegram_contacts WHERE telegram_id=$1 AND phone=$2`, chat2, "+"+d2).Scan(&linked)
	if linked != 1 {
		t.Fatal("номер должен остаться связанным с ботом")
	}
	// Теперь номер связан: следующий запрос кода сразу уходит в Telegram.
	time.Sleep(200 * time.Millisecond)
	st, m = call("/auth/send-otp", map[string]any{"phone": "+" + d2, "role": "customer", "channel": "telegram"})
	if st != http.StatusTooManyRequests && (st != 200 || data(m)["channel"] != "telegram") {
		t.Fatalf("после привязки код идёт в Telegram (или пауза): %d %v", st, m)
	}

	// 3. В Telegram другой номер — кода нет, бот объясняет.
	d3, d3tg, chat3 := digits(), digits(), newChat()
	st, m = call("/auth/send-otp", map[string]any{"phone": "+" + d3, "role": "customer", "channel": "telegram"})
	if st != http.StatusConflict || m["code"] != "telegram_link_required" {
		t.Fatalf("просьба кода в Telegram без привязки: ждали 409, получили %d %v", st, m)
	}
	tg.say(chat3, "/start "+tokenOf(m), nil)
	tg.wait(t, chat3, "поделитесь номером")
	before := tg.count(chat3)
	tg.say(chat3, "", map[string]any{"phone_number": "+" + d3tg, "user_id": chat3})
	no := tg.wait(t, chat3, "не совпадают")
	if !strings.Contains(no.Text, spaced(d3tg)) || strings.Contains(no.Text, d3[3:10]) || six.MatchString(strings.ReplaceAll(strings.ReplaceAll(no.Text, spaced(d3tg), ""), "•", "")) {
		t.Fatalf("бот называет номер этого Telegram, прячет середину введённого и не шлёт код: %q", no.Text)
	}
	if tg.count(chat3) != before+1 {
		t.Fatalf("на несовпавший номер приходит одно объяснение, пришло %d сообщений", tg.count(chat3)-before)
	}
	var codes int
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM otps WHERE phone=$1`, "+"+d3).Scan(&codes)
	if codes != 0 {
		t.Fatalf("для несовпавшего номера код создаваться не должен, в базе %d", codes)
	}

	// 4. Чужой контакт из адресной книги не привязывается.
	chat4 := newChat()
	tg.say(chat4, "", map[string]any{"phone_number": "+" + digits(), "user_id": chat4 + 1})
	tg.wait(t, chat4, "собственный номер")
	var foreign int
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM telegram_contacts WHERE telegram_id=$1`, chat4).Scan(&foreign)
	if foreign != 0 {
		t.Fatal("чужой контакт не должен попадать в привязки")
	}

	// 5. Устаревшая или выдуманная метка — просьба запросить код заново.
	chat5 := newChat()
	tg.say(chat5, "/start login_AAAAAAAAAAAAAAAAAAAAAA", nil)
	tg.wait(t, chat5, "устарела")
}
