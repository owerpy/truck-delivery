package entity

import "testing"

func TestVehicleCatalog(t *testing.T) {
	t.Cleanup(func() { SetVehicles(builtinVehicles) })
	if VehicleType("avtovoz").Valid() || !VehicleTypeLabo.Valid() {
		t.Fatal("до добавления автовоза его быть не должно, а Лабо – есть")
	}
	for _, v := range builtinVehicles {
		if VehicleIcons[v.Icon] == "" {
			t.Errorf("нет иконки %q", v.Icon)
		}
	}
	SetVehicles(append(BuiltinVehicles(),
		VehicleSpec{Code: "avtovoz", NameRu: "Автовоз", Words: "автовоз, Avtovoz"},
		VehicleSpec{Code: "kran", NameRu: "Кран", Words: "автокран", Hidden: true}))
	if !VehicleType("avtovoz").Valid() || !VehicleType("kran").Valid() {
		t.Error("новая и скрытая машины должны приниматься")
	}
	for text, want := range map[string]string{
		"Керак 2 та САМОСВАЛ, Тошкент": "samosval",
		"samosvallar kerak": "samosval",
		"нужны самосвалы на щебень":    "samosval",
		"автосамосвал не подходит":     "",
		"автосамосвал или самосвал":    "samosval",
		"нужен тент 20 тонн":           "closed",
		"автокран (скрытый)":           "",
		"АВТОВОЗ керак":                "avtovoz",
		"камаз самосвал 20 т":          "samosval",
		"Камаз 15 т":                   "kamaz",
		"нужна мега фура":              "mega",
		"мегаполис, центральный рынок": "",
		"исузу реф 5 тонн":             "ref_5",
		"Рефрижератор 20 т":            "refrigerator",
	} {
		if got := VehicleFor(text, ""); got != want {
			t.Errorf("%q: %q, ждали %q", text, got, want)
		}
	}
}

func TestVehicleFor(t *testing.T) {
	SetVehicles(BuiltinVehicles())
	for _, c := range []struct{ text, cur, want string }{
		{"Buxoro → Shahrisabz\n\nTentofka\n\n💰 4 mln", "open", "closed"},
		{"ТЕНТ керак 20 т", "", "closed"},
		{"tent yoki ref kerak", "refrigerator", "refrigerator"},
		{"tent yoki ref kerak", "", ""},
		{"tent yoki ref kerak", "open", "open"},
		{"камаз самосвал", "open", "samosval"},
		{"камаз самосвал", "kamaz", "samosval"},
		{"Камаз 15 т", "open", "kamaz"},
		{"Chakman tent", "shacman", "closed"},
		{"isuzu ref 5 t", "refrigerator", "ref_5"},
		{"Isuzu 10 t kerak", "isuzu_10", "isuzu_10"},
		{"трал керак", "flatbed", "tral"},
		{"мега фура тент", "mega", "mega"},
		{"Yuk bor, mashina kerak", "open", "open"},
		{"паспорт, транспорт керак", "", ""},
		{"Toshkent kompetent", "", ""},
		{"Laboratoriya jihozlari, лабораторное оборудование", "closed", "closed"},
		{"", "", ""},
	} {
		if got := VehicleFor(c.text, c.cur); got != c.want {
			t.Errorf("%q при %q: %q, ждали %q", c.text, c.cur, got, c.want)
		}
	}
}
