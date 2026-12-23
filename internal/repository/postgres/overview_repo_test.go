package postgres

import "testing"

func TestSearchPatterns(t *testing.T) {
	cases := []struct{ q, like, phone string }{
		{"", "", ""},
		{"  ", "", ""},
		{" Ташкент ", "%Ташкент%", ""},
		{`50%_a\`, `%50\%\_a\\%`, ""},
		{"+998 (90) 000-01-01", "%+998 (90) 000-01-01%", "%998900000101%"},
		{"90 0", "%90 0%", "%900%"},
		{"12", "%12%", ""},
		{"X8J7F9", "%X8J7F9%", ""}, // номер заявки с цифрами — не телефон
		{"Ov-9e4cf3", "%Ov-9e4cf3%", ""},
	}
	for _, c := range cases {
		if got := likePattern(c.q); got != c.like {
			t.Errorf("likePattern(%q) = %q, ждали %q", c.q, got, c.like)
		}
		if got := phonePattern(c.q); got != c.phone {
			t.Errorf("phonePattern(%q) = %q, ждали %q", c.q, got, c.phone)
		}
	}
}
