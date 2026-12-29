package adparse

import (
	"strings"
	"testing"
	"time"
)

// Живые объявления водителей с доски, без номеров.
func TestTruckAds(t *testing.T) {
	posted := time.Date(2026, 12, 28, 18, 0, 0, 0, time.FixedZone("T", 5*3600)) // понедельник
	for _, c := range []struct {
		text, from, goals, day string
		kg                     float64
		any                    bool
	}{
		{"Toshkentdan vodiy tomonga boʻsh Isuzu bor 7 tonnali\nYuk boʻsa tel qilila", "Ташкент", "Ферганская долина", "", 7000, false},
		{"Toshkentdan Samarqand\n\nSurhandaryo Qashqadaryoga \n\n20tonnali ref bor yuk olamiz", "Ташкент", "Самарканд, Сурхандарья, Кашкадарья", "", 20000, false},
		{"Navoiydan Samarqand Toshkentgacha \nLabo mashinamiz boʻsh", "Навои", "Самарканд, Ташкент", "", 0, false},
		{"Toshkentdan\n\nSamarqandga\n\nSeyshanbaga\n\nYuk kerak \n\n125kubali paravoz", "Ташкент", "Самарканд", "2026-12-29", 0, false},
		{"Хоразимдан гурлан дан тошкен га shu yonalishda tent bor", "Хорезм", "Ташкент", "", 0, false},
		{"Самаркандда буш исузу бор 5т, эртага исталган томонга юк оламиз", "Самарканд", "", "2026-12-29", 5000, true},
		{"Buxoroda 3 ta bo'sh fura bor, bugun, 25 t, viloyatlarga yuk olamiz", "Бухара", "", "2026-12-28", 25000, true},
		{"Toshkentdan Buxoroga labo bo'sh 800 kg", "Ташкент", "Бухара", "", 800, false},
	} {
		if !IsOffer(c.text) {
			t.Errorf("%q – это машина", c.text)
		}
		var got []string
		for _, g := range Goals(c.from, c.text) {
			got = append(got, g.Region)
		}
		if s := strings.Join(got, ", "); s != c.goals {
			t.Errorf("%q: куда %q, ждали %q", c.text, s, c.goals)
		}
		if kg := Capacity(c.text); kg != c.kg {
			t.Errorf("%q: берёт %g, ждали %g", c.text, kg, c.kg)
		}
		day := ""
		if d, ok := FreeOn(c.text, posted); ok {
			day = d.Format("2006-01-02")
		}
		if day != c.day {
			t.Errorf("%q: день %q, ждали %q", c.text, day, c.day)
		}
		if Anywhere(c.text) != c.any {
			t.Errorf("%q: куда угодно %v", c.text, !c.any)
		}
	}
	if !IsLogist("Men logistman, Isuzu mashina topib bera olaman") || IsLogist("Logist kerak emas, bo'sh isuzu bor") {
		t.Error("логист")
	}
}
