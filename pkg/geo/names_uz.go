package geo

import (
	"strings"
	"unicode"
)

// Названия областей по-узбекски – те же, что в приложении и мини-аппе.
var regionUz = map[string]string{
	"Ташкент":              "Toshkent",
	"Ташкентская область":  "Toshkent viloyati",
	"Самарканд":            "Samarqand",
	"Бухара":               "Buxoro",
	"Андижан":              "Andijon",
	"Фергана":              "Farg‘ona",
	"Наманган":             "Namangan",
	"Кашкадарья":           "Qashqadaryo",
	"Сурхандарья":          "Surxondaryo",
	"Хорезм":               "Xorazm",
	"Навои":                "Navoiy",
	"Джизак":               "Jizzax",
	"Сырдарья":             "Sirdaryo",
	"Каракалпакстан":       "Qoraqalpog‘iston",
	"Узбекистан":           "O‘zbekiston",
	"Россия":               "Rossiya",
	"Казахстан":            "Qozog‘iston",
	"Таджикистан":          "Tojikiston",
	"Туркменистан":         "Turkmaniston",
	"Кыргызстан":           "Qirg‘iziston",
	"Башкортостан":         "Boshqirdiston",
	"Новосибирская обл.":   "Novosibirsk viloyati",
	"Свердловская обл.":    "Sverdlovsk viloyati",
	"Челябинская обл.":     "Chelyabinsk viloyati",
	"Оренбургская обл.":    "Orenburg viloyati",
	"Самарская обл.":       "Samara viloyati",
	"Краснодарский край":   "Krasnodar o‘lkasi",
	"Ростовская обл.":      "Rostov viloyati",
	"Тюменская обл.":       "Tyumen viloyati",
	"Караганда":            "Qarag‘andi",
	"Актобе":               "Aqto‘be",
	"Тараз":                "Taraz",
	"Кызылорда":            "Qizilo‘rda",
	"Павлодар":             "Pavlodar",
	"Костанай":             "Qostanay",
	"Усть-Каменогорск":     "O‘skemen",
	"Согдийская обл.":      "Sug‘d viloyati",
	"Хатлонская обл.":      "Xatlon viloyati",
	"ГБАО":                 "TBAV",
	"РРП":                  "RRT",
	"Ахалский велаят":      "Ahal velayati",
	"Балканский велаят":    "Balkan velayati",
	"Дашогузский велаят":   "Dashoguz velayati",
	"Лебапский велаят":     "Lebap velayati",
	"Марыйский велаят":     "Mari velayati",
	"Чуйская обл.":         "Chuy viloyati",
	"Ошская обл.":          "O‘sh viloyati",
	"Джалал-Абадская обл.": "Jalolobod viloyati",
	"Иссык-Кульская обл.":  "Issiqko‘l viloyati",
	"Нарынская обл.":       "Narin viloyati",
	"Таласская обл.":       "Talas viloyati",
	"Баткенская обл.":      "Batken viloyati",
	"Москва":               "Moskva",
	"Санкт-Петербург":      "Sankt-Peterburg",
	"Татарстан":            "Tatariston",
	"Алматы":               "Almati",
	"Астана":               "Ostona",
	"Шымкент":              "Chimkent",
	"Душанбе":              "Dushanbe",
	"Бишкек":               "Bishkek",
	"Ош":                   "O‘sh",
	"Ашхабад":              "Ashxabod",
	Valley:                 "Farg‘ona vodiysi",
	"Беларусь":             "Belarus",
	"Грузия":               "Gruziya",
	"Азербайджан":          "Ozarbayjon",
	"Армения":              "Armaniston",
	"Турция":               "Turkiya",
	"Китай":                "Xitoy",
	"Иран":                 "Eron",
	"Афганистан":           "Afg‘oniston",
	"Монголия":             "Mongoliya",
	"Литва":                "Litva",
	"Латвия":               "Latviya",
	"Польша":               "Polsha",
	"Германия":             "Germaniya",
	"Украина":              "Ukraina",
	"Баку":                 "Boku",
	"Стамбул":              "Istanbul",
	"Киев":                 "Kiyev",
}

var latin = map[rune]string{
	'а': "a", 'б': "b", 'в': "v", 'г': "g", 'д': "d", 'е': "e", 'ё': "yo", 'ж': "j", 'з': "z", 'и': "i", 'й': "y", 'к': "k", 'л': "l", 'м': "m",
	'н': "n", 'о': "o", 'п': "p", 'р': "r", 'с': "s", 'т': "t", 'у': "u", 'ф': "f", 'х': "x", 'ц': "s", 'ч': "ch", 'ш': "sh", 'щ': "sh", 'ъ': "", 'ы': "i",
	'ь': "", 'э': "e", 'ю': "yu", 'я': "ya", 'қ': "q", 'ғ': "g‘", 'ў': "o‘", 'ҳ': "h",
}

// Latin – название города узбекской латиницей: "Тобольск" → "Tobolsk".
func Latin(s string) string {
	var b strings.Builder
	for _, r := range s {
		l, ok := latin[unicode.ToLower(r)]
		switch {
		case !ok:
			b.WriteRune(r)
		case unicode.IsUpper(r) && l != "":
			b.WriteString(strings.ToUpper(l[:1]) + l[1:])
		default:
			b.WriteString(l)
		}
	}
	return b.String()
}

// RegionUz – название области по-узбекски; незнакомое пишем латиницей.
func RegionUz(ru string) string {
	if s, ok := regionUz[ru]; ok {
		return s
	}
	return Latin(ru)
}
