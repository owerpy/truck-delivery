//go:build e2e

// Вход проверяющих магазинов на живом сервере: постоянный код для номера из
// REVIEW_LOGINS и блокировка после пяти неверных кодов.
//
// Сервер запускается с REVIEW_LOGINS="<E2E_REVIEW_PHONE>:<E2E_REVIEW_CODE>".
package e2e

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"testing"
	"time"
)

func TestReviewLoginAndBruteForceLock(t *testing.T) {
	base, phone, code := os.Getenv("E2E_BASE"), os.Getenv("E2E_REVIEW_PHONE"), os.Getenv("E2E_REVIEW_CODE")
	if base == "" || phone == "" || code == "" {
		t.Skip("нужны E2E_BASE, E2E_REVIEW_PHONE, E2E_REVIEW_CODE")
	}
	post := func(path string, body map[string]any) (int, map[string]any) {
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

	// 1. Постоянный код работает для обеих ролей.
	for _, role := range []string{"customer", "driver"} {
		if st, _ := post("/auth/send-otp", map[string]any{"phone": phone, "role": role}); st != 200 {
			t.Fatalf("send-otp %s: %d", role, st)
		}
		st, m := post("/auth/verify-otp", map[string]any{"phone": phone, "code": code, "role": role})
		if st != 200 {
			t.Fatalf("verify-otp %s: %d %v", role, st, m)
		}
		data, _ := m["data"].(map[string]any)
		if data == nil || data["access_token"] == "" {
			t.Fatalf("нет токена для %s: %v", role, m)
		}
	}

	// 2. Пять неверных кодов — блокировка, даже верный код не проходит.
	post("/auth/send-otp", map[string]any{"phone": phone, "role": "customer"})
	for i := 1; i <= 4; i++ {
		if st, _ := post("/auth/verify-otp", map[string]any{"phone": phone, "code": "000000", "role": "customer"}); st != 401 {
			t.Fatalf("неверный код %d: ждали 401, получили %d", i, st)
		}
	}
	if st, _ := post("/auth/verify-otp", map[string]any{"phone": phone, "code": "000000", "role": "customer"}); st != 429 {
		t.Fatalf("пятый неверный код: ждали 429, получили %d", st)
	}
	if st, _ := post("/auth/verify-otp", map[string]any{"phone": phone, "code": code, "role": "customer"}); st != 429 {
		t.Fatalf("во время блокировки верный код не должен проходить: %d", st)
	}

	// 3. Блокировка одного номера не задевает другие.
	// новый номер на каждый прогон: иначе после пяти прогонов заблокировался бы и он
	other := fmt.Sprintf("+99891%07d", time.Now().UnixNano()%10000000)
	post("/auth/send-otp", map[string]any{"phone": other, "role": "customer"})
	if st, _ := post("/auth/verify-otp", map[string]any{"phone": other, "code": "000000", "role": "customer"}); st != 401 {
		t.Fatalf("другой номер: ждали 401, получили %d", st)
	}
}
