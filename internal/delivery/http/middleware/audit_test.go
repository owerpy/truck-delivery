package middleware

import (
	"net/http"
	"testing"
)

func TestStaffAllows(t *testing.T) {
	const base = "/api/v1/admin"
	cases := []struct {
		role, method, path string
		want               bool
	}{
		{"viewer", http.MethodGet, base + "/people", true},
		{"viewer", http.MethodGet, base + "/team", true},
		{"viewer", http.MethodPatch, base + "/support/tickets/:id", false},
		{"viewer", http.MethodPut, base + "/goals", false},
		{"operator", http.MethodPatch, base + "/documents/:id", true},
		{"operator", http.MethodPatch, base + "/support/tickets/:id", true},
		{"operator", http.MethodPatch, base + "/users/:id/block", false},
		{"operator", http.MethodPatch, base + "/orders/:id/cancel", false},
		{"operator", http.MethodPost, base + "/deletion-requests/:id/execute", false},
		{"admin", http.MethodPatch, base + "/users/:id/block", true},
		{"admin", http.MethodPatch, base + "/orders/:id/cancel", true},
		{"admin", http.MethodPut, base + "/goals", true},
		{"admin", http.MethodPut, base + "/rules/stale", false},
		{"admin", http.MethodPost, base + "/team", false},
		{"admin", http.MethodDelete, base + "/team/:id", false},
		{"admin", http.MethodPost, base + "/app/releases", false},
		{"owner", http.MethodPut, base + "/rules/stale", true},
		{"owner", http.MethodDelete, base + "/team/:id", true},
		{"", http.MethodPatch, base + "/documents/:id", false},
		{"boss", http.MethodPatch, base + "/documents/:id", false},
	}
	for _, c := range cases {
		if got := staffAllows(c.role, c.method, c.path); got != c.want {
			t.Errorf("%s %s %s: %v, нужно %v", c.role, c.method, c.path, got, c.want)
		}
	}
}

func TestClip(t *testing.T) {
	long := ""
	for i := 0; i < 300; i++ {
		long += "я"
	}
	if s := clip(long).(string); len([]rune(s)) != 201 {
		t.Errorf("длинная строка обрезана до %d знаков", len([]rune(s)))
	}
	if clip(7) != 7 || clip("коротко") != "коротко" {
		t.Error("короткие значения должны остаться как есть")
	}
}
