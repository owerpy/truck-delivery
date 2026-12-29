package adparse

import "testing"

const three = `🚛 🇷🇺 ОРЕНБУРГ — 🇺🇿 ҚАШҚАДАРЁ, КИТОБ

🚚 ТЕНТ / РЕФ — ФАРҚИ ЙЎҚ
❗ 2 ТА ФУРА КЕРАК
📦 ЮК: ОТРУБИ (КЕПАК)
⚖️ 22 500 КГ

📞 90 111 11 11

🇧🇾 Беларусь
🇺🇿 Тошкент
23.5 ± тонны
3.TENT
Груз пиломатериалы
90 222 22 22

🇷🇺САМАРА🇺🇿 ТАШКЕНТ
🏗 ГРУЗ ГОТОВ
⚖️ВЕСЬ: 23 T
REF TENT FARQI YOQ
90 333 33 33`

func TestSplit(t *testing.T) {
	ps := Split(three)
	want := []struct {
		from, to, phone, cargo string
		kg                     float64
	}{
		{"Оренбургская обл.", "Кашкадарья", "+998901111111", "Отруби", 22500},
		{"Беларусь", "Ташкент", "+998902222222", "Пиломатериалы", 23500},
		{"Самарская обл.", "Ташкент", "+998903333333", "", 23000},
	}
	if len(ps) != len(want) {
		t.Fatalf("грузов %d: %+v", len(ps), ps)
	}
	for i, w := range want {
		p := ps[i]
		if p.Route.From.Region != w.from || p.Route.To.Region != w.to || p.Phone != w.phone || Cargo(p.Text, "") != w.cargo || Weight(p.Text) != w.kg {
			t.Errorf("%d: %s → %s %s %q %g", i, p.Route.From.Region, p.Route.To.Region, p.Phone, Cargo(p.Text, ""), Weight(p.Text))
		}
		if Split(p.Text) != nil {
			t.Errorf("%d делится ещё раз", i)
		}
	}
	// телефон один на два груза
	ps = Split("Минск -\nСамарканд\nГруз 20т\nмедикаменты\n\nНовополоцк (Белоруссия) - Зарафшан\nГруз 22т\n901234567")
	if len(ps) != 2 || ps[0].Phone != "+998901234567" || ps[1].Phone != ps[0].Phone || Weight(ps[0].Text) != 20000 || Weight(ps[1].Text) != 22000 {
		t.Errorf("один телефон: %+v", ps)
	}
	for _, one := range []string{
		"Toshkent ➡️ Samarqand ➡️ Toshkent\nREF\n901234567",                       // туда и обратно
		"Астана - Наманган\nКараганда - Наманган\n22 тонна масла\n901234567",      // грузят в двух местах
		"наманган → Xorazm\n24 t\n901234567\nE'lon matni:\nНаманган\nXorazm\nYem", // тот же маршрут ещё раз
		"Нижнекамск — Ангрен\nГруз: Гранула\nРастаможка: Ташкент\n901234567", "", "\n\n",
	} {
		if ps := Split(one); ps != nil {
			t.Errorf("лишнее деление %q: %d", one, len(ps))
		}
	}
}

func TestIsOffer(t *testing.T) {
	for text, want := range map[string]bool{
		"Toshkentdan Samarqandga\n20tonnali ref bor yuk olamiz":                        true,
		"Санкт-Петербург - Узбекистан\nЕсть реф\nСрочно йук оламиз":                    true,
		"Maskva toshkentga 1 tent bosh yuk bolsa aloqaga chiqing":                      true,
		"Toshkentdan Samarqandga\nYuk kerak\n125kubali paravoz":                        true,
		"Labo mashinamiz boʻsh\nKichik yuklar uchun":                                   true,
		"BO‘SH TRAL — PLASHATKA BOR!\nYuk kerak!":                                      true,
		"ISUZU ДОГРУЗ\nЕсть свободное место\nИщем попутный груз":                       true,
		"2 tonna yuk e’loningizni ko‘rdim. Men logistman, Isuzu mashina topib beraman": true,
		"YUK MOSHINA KERAK! CHUST - SAMARQAND 5 TONNA":                                 false,
		"Nukusdan Buxoroga yuk bor fura kerak":                                         false,
		"Yuk bor, Isuzu kerak, bo'sh mashina bo'lsa yozing":                            false,
		"Груз готов, нужен тент":                                                       false,
		"Logist kerak emas. Toshkentdan Navoiyga shifer":                               false,
		"": false,
	} {
		if got := IsOffer(text); got != want {
			t.Errorf("%q: %v", text, got)
		}
	}
}

func TestWeight(t *testing.T) {
	for text, want := range map[string]float64{
		"15/16 tonna": 16000, "20-25 tonnagacha yuk": 25000, "7.. 8 tonna yuk bor": 8000, "30,35 тонна чигит": 35000, "24.25 t": 25000,
		"22,5т": 22500, "23.5 ± тонны": 23500, "9TOʻNNA": 9000, "yuk 800-900kg chiqadi": 900, "⚖️ 22 500 КГ": 22500, "Вес: 23\nОплата: нал": 23000,
		"Fura 20–25 t · Tentli\n📦 Og'irlik: 24.5 tonna": 24500, "10 tonnali isuzi kerak": 0, "Присеп 10 тн. Исузилар керак": 0, "400 tonna bug'doy": 0,
		"Surhandaryoga12ton yuk bor": 12000, "20LI RAZMER\n10 TONNA": 10000, "тел 90 123 45 67 т": 0, "105 KUB": 0, "": 0, "Чимкентга 7ёки 8 тн": 8000,
	} {
		if got := Weight(text); got != want {
			t.Errorf("%q: %g, ждали %g", text, got, want)
		}
	}
	for _, c := range []struct {
		text     string
		ai, want float64
	}{
		{"пиез 25т еки 35т", 35000, 35000}, {"10 tonnali isuzi kerak", 10000, 0}, {"yuk bor", 3000, 0}, {"Вес: 15", 15000, 15000},
		{"30,35 тонна", 30350, 35000}, {"20 tonna", 20000, 20000}, {"7.. 8 tonna", 7500, 8000},
	} {
		if got := FixWeight(c.text, c.ai); got != c.want {
			t.Errorf("%q от ИИ %g: %g, ждали %g", c.text, c.ai, got, c.want)
		}
	}
}

func TestCargo(t *testing.T) {
	for _, c := range []struct{ text, ai, want string }{
		{"TOSHKENT-NAVOIY\nSHIFER 1000 TA\nTENT KERAK", "", "Шифер"},
		{"30 тонна чигит бор", "пиломатериалы", "Семена хлопка"},
		{"YUK TURI: MAGʻIZ", "строительные материалы", "Орехи"},
		{"ISUZI kerak 6-7 T", "исузи", ""},
		{"24 тонна yuk", "24 тонна", ""},
		{"Mebel, maishiy texnika", "", "Мебель, бытовая техника"},
		{"📦 Груз: Колёсный погрузчик", "", "Колёсный погрузчик"},
		{"ЮК БОР (Ип)", "", "Пряжа"},
		{"Кола базадан юк бор", "", ""},
		{"Pustoy kantiner 12 metrli", "", "Пустой контейнер"},
		{"yuk bor", "двери", "Двери"},
		{"Yuk\n----\nNamangandan Toshkentga tuxum", "", "Яйца"},
		{"Toshkentdan Unga", "", ""},
	} {
		if got := Cargo(c.text, c.ai); got != c.want {
			t.Errorf("%q (%q): %q, ждали %q", c.text, c.ai, got, c.want)
		}
	}
	for ru, uz := range map[string]string{"Шифер": "Shifer", "Мебель, бытовая техника": "Mebel, maishiy texnika", "Двери": "Двери", "": "", "Пустой контейнер": "Bo‘sh konteyner"} {
		if got := CargoUz(ru); got != uz {
			t.Errorf("%q: %q", ru, got)
		}
	}
}

func TestPrice(t *testing.T) {
	for _, c := range []struct {
		text, ai string
		abroad   bool
		want     string
	}{
		{"Нарх килосига 300 сумдан", "", false, "300 сум/кг"}, {"Килосига 300 сум", "300 сум", false, "300 сум/кг"}, {"250 SOMDAN", "", false, "250 сум/кг"},
		{"Narxi:6.000.000", "", false, "6 000 000 сум"}, {"6600 000\nПЕПСИ", "", false, "6 600 000 сум"}, {"25 TN. 13.5 MLN", "", false, "13.5 млн"},
		{"Fraxt 5mln 800", "5 млн 800", false, "5 млн 800"}, {"Narhi 4.500", "4.500", false, "4 500 000 сум"}, {"💵 3900 НАЛИЧНЫМИ", "3900", true, "3900$"},
		{"🪙3600$", "", true, "3600$"}, {"$4.500 srochno", "", true, "4500$"}, {"Narxi kelishiladi", "договорная", false, "договорная"},
		{"NARX: +998 90 123 45 67", "", false, ""}, {"25 tonna 1000 ta", "", false, ""}, {"yuk bor", "", false, ""},
	} {
		if got := Price(c.text, c.ai, c.abroad); got != c.want {
			t.Errorf("%q (%q): %q, ждали %q", c.text, c.ai, got, c.want)
		}
		if got := Price(c.text, c.want, c.abroad); got != c.want {
			t.Errorf("%q второй проход: %q", c.text, got)
		}
	}
}

func TestVehicle(t *testing.T) {
	for _, c := range []struct {
		text, cur string
		kg        float64
		want      string
	}{
		{"Тент ёки реф керак", "open", 0, "closed"}, {"Тент ёки реф керак", "refrigerator", 0, "refrigerator"}, {"Fura kerak", "", 0, "closed"},
		{"Isuzu kerak", "", 3000, "isuzu_5"}, {"Isuzu kerak", "isuzu_5", 8000, "isuzu_10"}, {"Katta isuzi kerak", "isuzu_5", 2000, "isuzu_10"},
		{"танар кере", "", 25000, "samosval"}, {"Chakman", "shacman", 0, "shacman"}, {"yuk bor", "", 0, ""}, {"Paravoz kk", "", 0, ""},
		{"ТЕНТ ПЛОЩАДКА ШАЛАНДА", "open", 0, "open"}, {"25 tonna, fura kerak", "open", 0, "closed"}, {"Fura kerak, usti ochiq", "open", 0, "open"},
	} {
		if got := Vehicle(c.text, c.cur, c.kg); got != c.want {
			t.Errorf("%q (%q, %g): %q, ждали %q", c.text, c.cur, c.kg, got, c.want)
		}
	}
	if b := Bodies("Тент ёки реф"); len(b) != 2 {
		t.Errorf("оба кузова: %v", b)
	}
	if b := Bodies("рефинансирование, паркент"); len(b) != 0 {
		t.Errorf("не кузова: %v", b)
	}
}

func TestChatSpelling(t *testing.T) {
	if !IsOffer("Хоразимдан гурлан дан тошкен га shu yonalishda tent bor\n901112233") {
		t.Error("машина без груза – не груз")
	}
	for _, s := range []string{"3 ta tent bor yuk uchun kerak", "BITUM BOR 3 TA TENT FURA KERE", "Toshkentdan Buxoroga tent bor, kartoshka ortiladi", "Самарканд Навоий Катта исузу керак"} {
		if IsOffer(s) {
			t.Errorf("%q – груз", s)
		}
	}
	for text, want := range map[string]string{"SHIFR YUKLANADI": "Шифер", "20 kg qopda selos bor": "Силос", "груз КУХОННЫЙ ВЕШШИ ДО 7 ТОНН": "Кухонные вещи", "📦 Beton nasos (texnika)": "Бетононасос", "📦 ЮК: bar": ""} {
		if got := Cargo(text, "Bar"); got != want {
			t.Errorf("%q: %q, ждали %q", text, got, want)
		}
	}
	if got := Price("25t arpa bor\nNarxi 7m\n901112233", "", false); got != "7 млн" {
		t.Errorf("7m: %q", got)
	}
	if got := Price("FRAXT 9,500.\n901112233", "", false); got != "9 500 000 сум" {
		t.Errorf("9,500.: %q", got)
	}
	if got := Vehicle("5 тоннали исизу керак", "", 0); got != "isuzu_5" {
		t.Errorf("исизу: %q", got)
	}
}
