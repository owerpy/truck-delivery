package entity

import (
	"strings"
	"testing"
)

func TestAdMessage(t *testing.T) {
	d := DefaultAdMessage("truck_del_bot")
	if n, err := d.Normalize(); err != nil || n != d || d.Link != "@truck_del_bot" {
		t.Fatalf("исходный текст: %+v %v", n, err)
	}
	if DefaultAdMessage("").Link != "" {
		t.Error("без бота ссылки быть не должно")
	}
	for in, want := range map[string]string{
		"": "", " @Karvon_uz ": "@Karvon_uz", "karvon_uz": "@karvon_uz", "https://t.me/karvon_uz/": "@karvon_uz", "t.me/karvon_uz": "@karvon_uz",
		"https://t.me/+AbCdEf12345-_x": "https://t.me/+AbCdEf12345-_x",
	} {
		m, err := AdMessage{RU: "а", UZ: "b", Link: in}.Normalize()
		if err != nil || m.Link != want {
			t.Errorf("%q → %q %v, ждали %q", in, m.Link, err, want)
		}
	}
	for _, bad := range []AdMessage{
		{RU: "", UZ: "b"}, {RU: "а", UZ: " "}, {RU: strings.Repeat("я", 601), UZ: "b"}, {RU: "Привет {имя}", UZ: "b"},
		{RU: "а", UZ: "b", Link: "https://example.com/x"}, {RU: "а", UZ: "b", Link: "два слова"}, {RU: "а", UZ: "b", Link: "@ab"}, {RU: "а", UZ: "b", Link: "t.me/kanal/15"},
	} {
		if _, err := bad.Normalize(); err == nil {
			t.Errorf("приняли негодное: %+v", bad)
		}
	}
}
