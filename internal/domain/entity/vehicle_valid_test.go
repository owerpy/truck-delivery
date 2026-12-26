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
		"нужен тент 20 тонн":           "",
		"автокран (скрытый)":           "",
		"АВТОВОЗ керак":                "avtovoz",
		"камаз самосвал 20 т":          "samosval",
		"Камаз 15 т":                   "kamaz",
		"нужна мега фура":              "mega",
		"мегаполис, центральный рынок": "",
		"исузу реф 5 тонн":             "ref_5",
		"Рефрижератор 20 т":            "",
	} {
		if got := VehicleInText(text); got != want {
			t.Errorf("%q: %q, ждали %q", text, got, want)
		}
	}
}
