package geo

import "testing"

func TestDistricts(t *testing.T) {
	for _, c := range []struct{ text, from, to, a, b string }{
		{"Samarqand Zomin 5t", "Самарканд", "Джизак", "", "Заамин"},
		{"ШЕРОБОДДАН БОЙСУНГА ЮК БОР", "Сурхандарья", "Сурхандарья", "Шерабад", "Байсун"},
		{"Surxondaryoni\nOltinsoyidan\nSherobodga", "Сурхандарья", "Сурхандарья", "Алтынсай", "Шерабад"},
		{"Navoiy dan\n\nNurato Jesga", "Навои", "Навои", "", "Нурата"},
		{"ANDIJON BULOQBOSHIDAN\nQASHQADARYO KITOBGA", "Андижан", "Кашкадарья", "Булакбаши", "Китаб"},
		{"Buxoro Kogondan-Gʻijdivonga", "Бухара", "Бухара", "Каган", "Гиждуван"},
		{"Тоболск - ХОРАЗМ ( УРГАНЧ )", "Тюменская обл.", "Хорезм", "Тобольск", "Ургенч"},
		{"Toshkentdan Buxoroga yuk bor", "Ташкент", "Бухара", "", ""},
		{"Қорақалпоғистон (Нукус / Чимбой) ➔ Наманган", "Каракалпакстан", "Наманган", "Нукус", ""},
		{"yuk bor", "Ташкент", "Бухара", "", ""},
	} {
		if a, b := Districts(c.from, c.to, c.text); a.Ru != c.a || b.Ru != c.b {
			t.Errorf("%q: %q → %q, ждали %q → %q", c.text, a.Ru, b.Ru, c.a, c.b)
		}
	}
	if a, _ := Districts("Фергана", "Ташкент", "Qo'qondan Toshkentga"); a.Uz != "Qo‘qon" {
		t.Errorf("по-узбекски: %q", a.Uz)
	}
}

func TestPairs(t *testing.T) {
	for text, want := range map[string]string{
		"Tombov - Urganch":                "Тамбов → Хорезм",
		"Beruniydan shahrisabizga qovun":  "Каракалпакстан → Кашкадарья",
		"Беларус 🇧🇾\nБорисов\nТашкент":    "Борисов → Ташкент",
		"Москва Чеховdan\nVodiy Qoʻqonga": "Москва → Фергана",
		"JIZZAXDAN VODIYGA":               "Джизак → Ферганская долина",
		"Buxoroga Navoiydan yuk":          "Навои → Бухара",
		"Санкт-Петербург - Узбекистан":    "Санкт-Петербург → Узбекистан",
		"ШАХТЁРСК (ДНР) ➜ 🇺🇿 ФЕРГАНА":     "Шахтёрск → Фергана",
		"Тошкент Пискентга юк":            "Ташкент → Ташкентская область",
	} {
		ps := Pairs(text)
		if len(ps) != 1 || ps[0].From.Region+" → "+ps[0].To.Region != want {
			t.Errorf("%q: %+v, ждали %s", text, ps, want)
		}
	}
}

func TestFarName(t *testing.T) {
	for cur, want := range map[string]string{"НИЖНЕКАМСК": "Татарстан", "Иванова": "Иваново", "Улуғчат": "Улугчат", "Улан Батор": "Улан-Батор", "Ташкент": "Ташкент", "": "", "Zilol": "Zilol", "Самарская обл.": "Самарская обл."} {
		if got := FarName(cur, "груз"); got != want {
			t.Errorf("%q: %q, ждали %q", cur, got, want)
		}
	}
	if got := FarName("Беларус", "Беларус\nБорисов\nТашкент"); got != "Борисов" {
		t.Errorf("город страны: %q", got)
	}
}

func TestRegionUz(t *testing.T) {
	for ru, uz := range map[string]string{"Минск": "Minsk", "Грузия": "Gruziya", "Тобольск": "Tobolsk", "Челябинская обл.": "Chelyabinsk viloyati", "Щучинск": "Shuchinsk", "Zilol": "Zilol", "": ""} {
		if got := RegionUz(ru); got != uz {
			t.Errorf("%q: %q, ждали %q", ru, got, uz)
		}
	}
}

// Как пишут на самом деле: без апострофов, в два слова, с ошибками.
func TestSpelling(t *testing.T) {
	for text, want := range map[string]string{
		"Jarqurgondan denovga kamaz kerak": "Сурхандарья Джаркурган → Сурхандарья Денау",
		"Жарқурғондан Тошкентга":           "Сурхандарья Джаркурган → Ташкент ",
		"Toshkentdan Qumqorgonga":          "Ташкент  → Сурхандарья Кумкурган",
		"SIRDARYO - SARAOSIO\nGAZABLOK":    "Сырдарья  → Сурхандарья Сариасия",
		"Yangi yoldan ——\nYuqori Chirchiq": "Ташкентская область Янгиюль → Ташкентская область Юкоричирчик",
		"Namangandan Toshkent yangi yolga": "Наманган  → Ташкентская область Янгиюль",
		"Тошкент куйи чирчикдан Бухорога":  "Ташкентская область Куйичирчик → Бухара ",
		"Andijon Jala quduqdan Guzorga":    "Андижан Джалакудук → Кашкадарья Гузар",
		"🇧🇾 Могилёв\n🇺🇿 УРГАНЧ":            "Могилев  → Хорезм Ургенч",
		"🇹🇷 Коня\n🇺🇿 Тошкент":              "Конья  → Ташкент ",
		"🇰🇿 Nurjoli ➡️ 🇮🇷 Saraxs":          "Нур-Жолы  → Серахс ",
		"Navoiydan yangi mashina Buxoroga": "Навои  → Бухара ",
	} {
		ps := Pairs(text)
		if len(ps) != 1 {
			t.Errorf("%q: %+v", text, ps)
			continue
		}
		if got := ps[0].From.Region + " " + ps[0].From.Ru + " → " + ps[0].To.Region + " " + ps[0].To.Ru; got != want {
			t.Errorf("%q: %q, ждали %q", text, got, want)
		}
	}
}
