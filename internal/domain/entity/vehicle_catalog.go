package entity

import (
	_ "embed"
	"encoding/json"
	"sort"
	"strings"
	"sync/atomic"
	"unicode"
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
	{"labo", "Лабо / Дамас", "Labo / Damas", "Labo / Damas", 700, 100_000, 2_500, "labo", true, false, "", false},
	{"gazelle", "Газель (фургон)", "Gazel (furgon)", "Gazelle (van)", 1_500, 250_000, 4_000, "gazelle", true, false, "", false},
	{"isuzu_5", "Исузу 3-5 т", "Isuzu 3-5 t", "Isuzu 3-5 t", 5_000, 500_000, 6_500, "isuzu_5", true, false, "", false},
	{"ref_5", "Малый рефрижератор", "Kichik refrijerator", "Small reefer", 5_000, 700_000, 8_500, "ref_small", false, true, "исузу реф, isuzu ref", false},
	{"isuzu_10", "Исузу 10 т", "Isuzu 10 t", "Isuzu 10 t", 10_000, 900_000, 9_000, "isuzu_10", true, false, "", false},
	{"kamaz", "Камаз", "Kamaz", "Kamaz", 15_000, 1_100_000, 10_500, "kamaz", false, false, "камаз, kamaz", false},
	{"shacman", "Чакман", "Chakman", "Shacman", 25_000, 1_300_000, 12_000, "shacman", false, false, "", false},
	{"samosval", "Самосвал", "Samosval", "Dump truck", 25_000, 1_500_000, 13_000, "dump", false, true, "самосвал, samosval", false},
	{"open", "Бортовая шаланда", "Bortli shalanda", "Flatbed truck", 25_000, 1_700_000, 14_000, "open", false, false, "", false},
	{"closed", "Фура (тент)", "Fura (tentli)", "Tented truck", 25_000, 1_700_000, 14_000, "closed", true, false, "", false},
	{"mega", "Мега-фура", "Mega fura", "Mega trailer", 25_000, 1_900_000, 15_500, "mega", false, false, "мега фура, мега-фура, мегафура, mega fura, юмбо, jumbo, yumbo", false},
	{"refrigerator", "Рефрижератор", "Refrijerator", "Refrigerator", 22_000, 2_100_000, 17_000, "refrigerator", false, true, "", false},
	{"container", "Контейнеровоз", "Konteyner tashuvchi", "Container truck", 25_000, 1_800_000, 14_500, "container", false, true, "контейнеровоз, konteynerovoz", false},
	{"flatbed", "Площадка", "Maydoncha", "Platform", 25_000, 2_100_000, 16_000, "flatbed", false, false, "", false},
	{"tank", "Цистерна", "Sisterna", "Tanker", 25_000, 2_100_000, 16_000, "tank", false, true, "", false},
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

// VehicleInText ищет в объявлении слова, по которым узнают машину. Слово должно
// начинаться с начала: "самосвалы" подходит, "несамосвал" — нет.
func VehicleInText(text string) string {
	words := catalog.Load().words
	if len(words) == 0 {
		return ""
	}
	low := strings.ToLower(text)
	for _, w := range words {
		for from := 0; ; {
			i := strings.Index(low[from:], w.word)
			if i < 0 {
				break
			}
			i += from
			before := []rune(low[:i])
			if len(before) == 0 || !unicode.IsLetter(before[len(before)-1]) {
				return w.code
			}
			from = i + len(w.word)
		}
	}
	return ""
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
