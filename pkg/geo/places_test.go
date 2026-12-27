package geo

import (
	"strings"
	"testing"
)

func TestPlaceRegion(t *testing.T) {
	for in, want := range map[string]string{
		"To‘raqo‘rg‘on": "Наманган", "To'raqo'rg'on": "Наманган", "Тўрақўрғон": "Наманган", "Туракурган": "Наманган", "Toraqorgon tumani": "Наманган",
		"Shahrisabz": "Кашкадарья", "Шаҳрисабз": "Кашкадарья", "Шахрисабзга": "Кашкадарья", "Самарканд": "Самарканд", "Samarqand viloyati": "Самарканд",
		"Қўқон": "Фергана", "Каттақўрғон": "Самарканд", "Хўжайли": "Каракалпакстан", "Москва": "Москва", "Навой": "Навои", "Kitob": "Кашкадарья",
		"Иличовка": "", "": "", "Yuk bor": "",
	} {
		if got := PlaceRegion(in); got != want {
			t.Errorf("%q: %q, ждали %q", in, got, want)
		}
	}
}

func TestFixRoute(t *testing.T) {
	for _, c := range []struct{ name, from, to, text, wantFrom, wantTo string }{
		{"случай с экрана", "To‘raqo‘rg‘on", "Самарканд", "Assalomu alaykum!\n\nTo‘raqo‘rg‘ondan Shahrisabzga yuk bor.\n📦 Yuk: Mebel", "Наманган", "Кашкадарья"},
		{"верное не трогаем", "Ташкент", "Самарканд", "Toshkentdan Samarqandga yuk bor, narxi kelishiladi", "Ташкент", "Самарканд"},
		{"верное, кириллица", "Фергана", "Бухара", "ФАРҒОНАДАН БУХОРОГА 20 т", "Фергана", "Бухара"},
		{"район – та же область", "Наманган", "Ташкент", "Чуст туманидан Тошкентга юк бор", "Наманган", "Ташкент"},
		{"город области – не ошибка", "Ташкент", "Андижан", "Angrendan Andijonga", "Ташкент", "Андижан"},
		{"за рубеж не трогаем", "Ташкент", "Москва", "Buxorodan Toshkentdan Moskvaga", "Ташкент", "Москва"},
		{"транзит", "Андижан", "Москва", "Andijondan Toshkent orqali Moskvaga", "Андижан", "Москва"},
		{"несколько направлений", "Навои", "Хорезм", "Toshkentdan Buxoroga, Toshkentdan Samarqandga", "Ташкент", "Хорезм"},
		{"стрелка, случай с экрана", "Бухара", "Ташкентская область", "Buxoro → Shahrisabz\n\nTentofka\n\n💰 4 mln", "Бухара", "Кашкадарья"},
		{"стрелка-значок", "Бухара", "Самарканд", "🚛 БУХОРО ➡️ ШАҲРИСАБЗ 20т", "Бухара", "Кашкадарья"},
		{"тире", "Ташкент", "Самарканд", "Тошкент-Термиз. Юк 10 т", "Ташкент", "Сурхандарья"},
		{"слово с двумя значениями после стрелки", "Ташкент", "Самарканд", "Toshkent → Kitob", "Ташкент", "Кашкадарья"},
		{"подряд", "Навои", "Хорезм", "Toshkent Buxoro yuk bor", "Ташкент", "Бухара"},
		{"столбиком", "Навои", "Хорезм", "📍 Toshkent\n📍 Buxoro\nYuk: un", "Ташкент", "Бухара"},
		{"через город", "Ташкент", "Навои", "Toshkent - Samarqand - Urganch", "Ташкент", "Хорезм"},
		{"список маршрутов", "Навои", "Наманган", "Toshkent-Buxoro\nQarshi-Termiz\nJizzax-Nukus", "Навои", "Наманган"},
		{"список через запятую", "Ташкент", "Наманган", "Yuk bor: Toshkent, Buxoro, Navoiy", "Ташкент", "Наманган"},
		{"область со словом", "Бухара", "Ташкент", "Buxoro viloyati - Qashqadaryo viloyati", "Бухара", "Кашкадарья"},
		{"оба конца одинаковые", "Ташкент", "Ташкент", "Toshkentdan Buxoroga", "Ташкент", "Бухара"},
		{"стрелка за рубеж", "Ташкент", "Москва", "Toshkent → Moskva", "Ташкент", "Москва"},
		{"незнакомое село – верим ИИ", "Бухара", "Самарканд", "Buxoro → Qumrabot, Toshkent 90 123 45 67", "Бухара", "Самарканд"},
		{"по-русски", "Навои", "Самарканд", "Из Ташкента в Бухару 10 тонн", "Ташкент", "Бухара"},
		{"книга и поздравление – не города", "Ташкент", "Самарканд", "Kitob bor, bayram muborak, Toshkentdan Samarqandga", "Ташкент", "Самарканд"},
		{"Китаб с падежом", "Ташкент", "Самарканд", "Toshkentdan Kitobga yuk bor", "Ташкент", "Кашкадарья"},
		{"опечатка падежа", "Навои", "Ташкент", "Самарқандан Тошкентга", "Самарканд", "Ташкент"},
		{"область словом", "Навои", "Ташкент", "Сурхондарё вилоятидан Тошкент шаҳрига", "Сурхандарья", "Ташкент"},
		{"пустое место заполняем", "", "Ташкент", "Qarshidan Toshkentga", "Кашкадарья", "Ташкент"},
		{"незнакомое остаётся", "Иличовка", "Ташкент", "Иличовкадан Тошкентга", "Иличовка", "Ташкент"},
		{"текста нет", "Ташкент", "Бухара", "", "Ташкент", "Бухара"},
	} {
		f, to := FixRoute(c.from, c.to, c.text)
		if f != c.wantFrom || to != c.wantTo {
			t.Errorf("%s: %s → %s, ждали %s → %s", c.name, f, to, c.wantFrom, c.wantTo)
		}
		if f2, to2 := FixRoute(f, to, c.text); f2 != f || to2 != to {
			t.Errorf("%s: второй проход изменил маршрут: %s → %s", c.name, f2, to2)
		}
	}
}

// Одно и то же слово не должно вести в две области.
func TestPlacesUnique(t *testing.T) {
	seen := map[string]string{}
	for region, names := range placeNames {
		if !KnownRegion(region) {
			t.Errorf("нет области %q", region)
		}
		for _, n := range strings.Fields(names) {
			k := squeeze(placeKey(n))
			if r, ok := seen[k]; ok && r != region {
				t.Errorf("%q: и %s, и %s", n, r, region)
			}
			seen[k] = region
		}
	}
}

func FuzzFixRoute(f *testing.F) {
	f.Add("Toshkentdan Buxoroga", "Навои")
	f.Fuzz(func(t *testing.T, text, from string) {
		a, b := FixRoute(from, "Самарканд", text)
		if a2, b2 := FixRoute(a, b, text); a2 != a || b2 != b {
			t.Fatalf("непостоянно: %q %q → %q %q", a, b, a2, b2)
		}
	})
}
