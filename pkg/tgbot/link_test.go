package tgbot

import "testing"

func TestWebAppLink(t *testing.T) {
	cases := []struct{ base, open, want string }{
		{"", "order:1", ""},
		{"https://truck.example.uz/tma/", "", "https://truck.example.uz/tma/"},
		{"https://truck.example.uz/tma/", "order:abc", "https://truck.example.uz/tma/?open=order%3Aabc"},
		{"https://truck.example.uz/tma/?v=2", "return:x", "https://truck.example.uz/tma/?open=return%3Ax&v=2"},
	}
	for _, c := range cases {
		if got := WebAppLink(c.base, c.open); got != c.want {
			t.Fatalf("WebAppLink(%q,%q)=%q, ждали %q", c.base, c.open, got, c.want)
		}
	}
}
