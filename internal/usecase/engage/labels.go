package engage

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

var countryNames = map[string]string{"UZ": "Узбекистан", "RU": "Россия", "KZ": "Казахстан", "TJ": "Таджикистан",
	"TM": "Туркменистан", "KG": "Кыргызстан"}

// Place — как regionLabel() в приложении: внутри Узбекистана только область.
func Place(country, region string) string {
	switch {
	case country == "" && region == "":
		return "любая область"
	case region == "":
		return countryNames[country] + " · все области"
	case country == "" || country == "UZ":
		return region
	default:
		return countryNames[country] + " · " + region
	}
}

var vehicleNames = map[string]string{
	"open": "Бортовая шаланда", "closed": "Тентованный", "refrigerator": "Рефрижератор", "tank": "Цистерна",
	"flatbed": "Площадка", "shacman": "Чакман", "labo": "Лабо / Дамас", "gazelle": "Газель (фургон)",
	"isuzu_5": "Исузу 3-5 т", "isuzu_10": "Исузу 10 т",
}

func VehicleLabel(code string) string {
	if code == "" {
		return "любой кузов"
	}
	if n, ok := vehicleNames[code]; ok {
		return n
	}
	return code
}

// Tons — килограммы в тонны без лишних нулей: 3500 → «3,5».
func Tons(kg float64) string {
	s := strconv.FormatFloat(kg/1000, 'f', 1, 64)
	s = strings.TrimSuffix(s, ".0")
	return strings.Replace(s, ".", ",", 1)
}

// Money — «3 859 000 сум».
func Money(v float64) string {
	n := int64(math.Round(v))
	neg := n < 0
	if neg {
		n = -n
	}
	s := strconv.FormatInt(n, 10)
	var b strings.Builder
	for i, c := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteRune(' ')
		}
		b.WriteRune(c)
	}
	if neg {
		return "−" + b.String() + " сум"
	}
	return b.String() + " сум"
}

// plural — «1 груз, 2 груза, 5 грузов».
func plural(n int, one, few, many string) string {
	m10, m100 := n%10, n%100
	w := many
	switch {
	case m10 == 1 && m100 != 11:
		w = one
	case m10 >= 2 && m10 <= 4 && (m100 < 12 || m100 > 14):
		w = few
	}
	return fmt.Sprintf("%d %s", n, w)
}
