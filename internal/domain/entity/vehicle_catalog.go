package entity

import (
	_ "embed"
	"encoding/json"
	"sort"
	"strings"
	"sync/atomic"
	"unicode"
	"unicode/utf8"
)

// VehicleSpec — машина из списка: её заводят и меняют в админке.
type VehicleSpec struct {
	Code       string  `json:"code"`
	NameRu     string  `json:"name_ru"`
	NameUz     string  `json:"name_uz"`
	NameEn     string  `json:"name_en"`
	CapacityKg float64 `json:"capacity_kg"`
	BaseUZS    float64 `json:"base_uzs"`
	PerKmUZS   float64 `json:"per_km_uzs"`
	Icon       string  `json:"icon"`
	ByWeight   bool    `json:"by_weight"`
	ExactOnly  bool    `json:"exact_only"`
	Words      string  `json:"words"`
	Hidden     bool    `json:"hidden"`
}

// builtinVehicles — список на случай, если база ещё не прочитана (и для тестов).
// Ставки сверены с ценами в объявлениях о грузах (декабрь 2026): 20–25 т
// Ташкент→Джизак 4,5 млн, Ташкент→Навои 10 млн, Ташкент→Хорезм 16,6 млн;
// Исузу Фергана→Самарканд 4 млн; Чакман Ташкент→Кашкадарья 7 млн.
// Порядок тот же, что в приложении: сперва малотоннажные.
var builtinVehicles = []VehicleSpec{
	{"labo", "Лабо / Дамас", "Labo / Damas", "Labo / Damas", 700, 100_000, 2_500, "labo", true, false, "лабо, labo, дамас, damas", false},
	{"gazelle", "Газель (фургон)", "Gazel (furgon)", "Gazelle (van)", 1_500, 250_000, 4_000, "gazelle", true, false, "газель, газел, gazel", false},
	{"isuzu_5", "Исузу 3-5 т", "Isuzu 3-5 t", "Isuzu 3-5 t", 5_000, 500_000, 6_500, "isuzu_5", true, false, "", false},
	{"ref_5", "Малый рефрижератор", "Kichik refrijerator", "Small reefer", 5_000, 700_000, 8_500, "ref_small", false, true, "исузу реф, isuzu ref", false},
	{"isuzu_10", "Исузу 10 т", "Isuzu 10 t", "Isuzu 10 t", 10_000, 900_000, 9_000, "isuzu_10", true, false, "", false},
	{"kamaz", "Камаз", "Kamaz", "Kamaz", 15_000, 1_100_000, 10_500, "kamaz", false, false, "камаз, kamaz", false},
	{"shacman", "Чакман", "Chakman", "Shacman", 25_000, 1_300_000, 12_000, "shacman", false, false, "чакман, шакман, chakman, shakman, shacman", false},
	{"samosval", "Самосвал", "Samosval", "Dump truck", 25_000, 1_500_000, 13_000, "dump", false, true, "самосвал, samosval", false},
	{"open", "Бортовая шаланда", "Bortli shalanda", "Flatbed truck", 25_000, 1_700_000, 14_000, "open", false, false, "шаланда, shalanda, борт, bort", false},
	{"closed", "Фура (тент)", "Fura (tentli)", "Tented truck", 25_000, 1_700_000, 14_000, "closed", true, false, "тент, tent", false},
	{"mega", "Мега-фура", "Mega fura", "Mega trailer", 25_000, 1_900_000, 15_500, "mega", false, false, "мега фура, мега-фура, мегафура, mega fura, юмбо, jumbo, yumbo", false},
	{"refrigerator", "Рефрижератор", "Refrijerator", "Refrigerator", 22_000, 2_100_000, 17_000, "refrigerator", false, true, "реф, ref, холодильник", false},
	{"container", "Контейнеровоз", "Konteyner tashuvchi", "Container truck", 25_000, 1_800_000, 14_500, "container", false, true, "контейнеровоз, konteynerovoz", false},
	{"flatbed", "Площадка", "Maydoncha", "Platform", 25_000, 2_100_000, 16_000, "flatbed", false, false, "площадка, ploshadka, платформа, platforma", false},
	{"tank", "Цистерна", "Sisterna", "Tanker", 25_000, 2_100_000, 16_000, "tank", false, true, "цистерна, sisterna, tsisterna, бензовоз, benzovoz", false},
	{"tral", "Трал", "Tral", "Lowboy", 40_000, 3_000_000, 22_000, "lowboy", false, true, "трал, низкорамник, tral", false},
}

type vehicleCatalog struct {
	list   []VehicleSpec
	byCode map[string]VehicleSpec
	words  []vehicleWord
}

type vehicleWord struct{ word, code string }

var catalog atomic.Pointer[vehicleCatalog]

func init() { SetVehicles(builtinVehicles) }

// BuiltinVehicles — исходный список машин.
func BuiltinVehicles() []VehicleSpec { return append([]VehicleSpec(nil), builtinVehicles...) }

// SetVehicles подменяет список целиком: читатели видят либо старый, либо новый.
func SetVehicles(list []VehicleSpec) {
	c := &vehicleCatalog{list: append([]VehicleSpec(nil), list...), byCode: map[string]VehicleSpec{}}
	for _, v := range list {
		c.byCode[v.Code] = v
		for _, w := range strings.Split(v.Words, ",") {
			if w = strings.ToLower(strings.TrimSpace(w)); w != "" && !v.Hidden {
				c.words = append(c.words, vehicleWord{w, v.Code})
			}
		}
	}
	// Длинные слова первыми: "полуприцеп самосвал" точнее, чем "самосвал".
	sort.SliceStable(c.words, func(i, j int) bool { return len(c.words[i].word) > len(c.words[j].word) })
	catalog.Store(c)
}

// Vehicles — все машины по порядку, вместе со скрытыми.
func Vehicles() []VehicleSpec { return catalog.Load().list }

// Spec — данные машины по коду.
func (v VehicleType) Spec() (VehicleSpec, bool) {
	s, ok := catalog.Load().byCode[string(v)]
	return s, ok
}

// Valid — есть ли такая машина. Скрытую тоже принимаем: её могут прислать
// старая версия приложения и повтор старой заявки.
func (v VehicleType) Valid() bool { _, ok := v.Spec(); return ok }

// brandOnly — марка, а не кузов: "камаз самосвал" – это самосвал.
var brandOnly = map[string]bool{"kamaz": true, "shacman": true}

// notVehicle — слова, которые только начинаются как кузов: "лаборатория" – не "Лабо".
var notVehicle = []string{"лаборатор", "laborator", "реферат", "referat", "reforma", "реформ"}

// VehicleFor сверяет кузов, который разобрал ИИ, с текстом объявления.
// Назван в тексте – оставляем. Не назван, а в тексте стоит другой, и он один, –
// берём его. Слово сравниваем с начала: "самосвалы" подходит, "автосамосвал" – нет. Кузовов несколько ("тент или реф") или ни одного – не трогаем.
func VehicleFor(text, current string) string {
	low := strings.ToLower(text)
	type span struct{ from, to int }
	var taken []span
	found := map[string]bool{}
	for _, w := range catalog.Load().words { // длинные слова первыми: "исузу реф" раньше "реф"
		for from := 0; ; {
			i := strings.Index(low[from:], w.word)
			if i < 0 {
				break
			}
			i += from
			from = i + len(w.word)
			before, _ := utf8.DecodeLastRuneInString(low[:i])
			inside := false
			for _, t := range taken {
				inside = inside || i >= t.from && i < t.to
			}
			for _, n := range notVehicle {
				inside = inside || strings.HasPrefix(low[i:], n)
			}
			if inside || unicode.IsLetter(before) {
				continue
			}
			taken = append(taken, span{i, from})
			found[w.code] = true
		}
	}
	if found[current] && !brandOnly[current] {
		return current
	}
	bodies, brands := []string{}, []string{}
	for c := range found {
		if brandOnly[c] {
			brands = append(brands, c)
		} else {
			bodies = append(bodies, c)
		}
	}
	switch {
	case len(bodies) == 1:
		return bodies[0]
	case len(bodies) == 0 && len(brands) == 1:
		return brands[0]
	}
	return current
}

//go:embed vehicle_icons.json
var vehicleIconsRaw []byte

// VehicleIcons — готовый набор иконок: имя → SVG одним цветом (currentColor).
var VehicleIcons = func() map[string]string {
	m := map[string]string{}
	if err := json.Unmarshal(vehicleIconsRaw, &m); err != nil {
		panic("vehicle_icons.json: " + err.Error())
	}
	return m
}()
