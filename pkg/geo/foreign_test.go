package geo

import "testing"

func TestEmptyEnds(t *testing.T) {
	for _, c := range []struct{ text, from, to, fc, tc, wantFrom, wantTo, wantFC, wantTC string }{
		{"САМАРКАНД - БЕЛАРУСЬ МИНСК\n22 тонна груз готовь\n#SAMARQAND", "Самарканд", "", "UZ", "BY", "Самарканд", "Минск", "UZ", "BY"},
		{"САМАРҚАНД ➡️ 🇬🇪 ГРУЗИЯ\nТУРКМАН МАШИНАЛАРИ БЎЛСИН!", "Самарканд", "", "UZ", "Грузия", "Самарканд", "Грузия", "UZ", "Грузия"},
		{"🇧🇾 Минск -\n🇺🇿 Самарканд\n🇧🇾 Новополоцк (Белоруссия )- 🇺🇿 Зарафшан", "", "Самарканд", "BY", "UZ", "Минск", "Самарканд", "BY", "UZ"},
		{"Navoiy dan\n\nNurato Jesga\n\n2 tonna", "Навои", "", "UZ", "", "Навои", "Навои", "UZ", ""},
		// страны ИИ не назвал
		{"Toshkentdan Moskvaga yuk bor", "Ташкент", "", "UZ", "", "Ташкент", "Москва", "UZ", "RU"},
		{"Toshkentdan yuk bor. Moskva, Minsk", "Ташкент", "", "UZ", "", "Ташкент", "", "UZ", ""},
		// города в тексте нет – страна по коду; незнакомый код лучше не показывать
		{"Toshkentdan yuk", "Ташкент", "", "UZ", "PL", "Ташкент", "Польша", "UZ", "PL"},
		{"Toshkentdan yuk", "Ташкент", "", "UZ", "FR", "Ташкент", "", "UZ", "FR"},
		{"Toshkentdan yuk", "Ташкент", "", "UZ", "Франция", "Ташкент", "Франция", "UZ", "Франция"},
		// подпись канала – не направление
		{"Buxorodan yuk bor 5 tonna\n#БУХАРА #BUXORO", "Бухара", "", "UZ", "", "Бухара", "", "UZ", ""},
		{"Navoiy dan yuk bor\n#NAVOIY", "Навои", "", "UZ", "", "Навои", "", "UZ", ""},
		// одна область на обоих концах
		{"Тоболск - ХОРАЗМ ( УРГАНЧ )\nНужен: Тент", "Хорезм", "Хорезм", "UZ", "UZ", "Тюменская обл.", "Хорезм", "RU", "UZ"},
		{"Тоболск - ХОРАЗМ ( УРГАНЧ )\nНужен: Тент", "Тобольск", "Хорезм", "Россия", "UZ", "Тобольск", "Хорезм", "Россия", "UZ"},
		{"ШЕРОБОДДАН БОЙСУНГА ЮК БОР", "Сурхандарья", "Сурхандарья", "UZ", "UZ", "Сурхандарья", "Сурхандарья", "UZ", "UZ"},
		// заполненное не трогаем
		{"Toshkent - Moskva", "Ташкент", "Клайпеда", "UZ", "Литва", "Ташкент", "Клайпеда", "UZ", "Литва"},
		{"yuk bor", "", "", "", "", "", "", "", ""},
	} {
		f, to := FixRoute(c.from, c.to, c.text)
		f, to, fc, tc := FillAbroad(f, to, c.fc, c.tc, c.text)
		if f != c.wantFrom || to != c.wantTo || fc != c.wantFC || tc != c.wantTC {
			t.Errorf("%q:\n  %s(%s) → %s(%s), ждали %s(%s) → %s(%s)", c.text, f, fc, to, tc, c.wantFrom, c.wantFC, c.wantTo, c.wantTC)
		}
		if f2, t2 := FixRoute(f, to, c.text); f2 != f || t2 != to {
			t.Errorf("%q: второй проход меняет %s → %s на %s → %s", c.text, f, to, f2, t2)
		}
	}
}

func TestCaseApart(t *testing.T) {
	for text, want := range map[string][2]string{
		"Navoiy dan Buxoro ga yuk bor": {"Навои", "Бухара"},
		"Buxoro ga Navoiy dan yuk":     {"Навои", "Бухара"},
	} {
		if f, to := FixRoute("", "", text); f != want[0] || to != want[1] {
			t.Errorf("%q: %s → %s", text, f, to)
		}
	}
}

// Зарубежное имя не должно совпасть с нашим местом.
func TestFarNotOurs(t *testing.T) {
	for k, p := range farPlaces {
		if our, _, ok := find(k); ok {
			t.Errorf("%s (%s) – это и %s", p.name, k, our.region)
		}
	}
}
