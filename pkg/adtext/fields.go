package adtext

import (
	"regexp"
	"strconv"
	"strings"
)

var (
	phoneRe = regexp.MustCompile(`\+?\d[\d ()\x{a0}.\-]{7,20}\d`)
	// "5 млн 800", "11 mln 400 ming" – миллионы и тысячи отдельно
	mlnRe = regexp.MustCompile(`(?i)^(\d{1,3})\s*(?:млн|mln|миллион\S*|million)\.?\s*(\d{3})\s*(?:тыс\S*|ming|минг|т\.?)?\s*(?:so['‘’ʻ\x60]?m|сум|сўм|sum|som|uzs)?\.?$`)
)

// Phone достаёт из текста первый номер: узбекский – с кодом страны, чужой – как
// написан, но с плюсом. Пусто – номера нет.
func Phone(text string) string {
	for _, m := range phoneRe.FindAllString(text, -1) {
		d := digits(m)
		switch { // два номера через пробел попадают в одно совпадение – берём первый
		case len(d) > 12 && strings.HasPrefix(d, "998"):
			d = d[:12]
		case len(d) == 18:
			d = d[:9]
		}
		switch {
		case len(d) == 9 && !strings.HasPrefix(m, "+"):
			return "+998" + d
		case len(d) == 12 && strings.HasPrefix(d, "998"):
			return "+" + d
		case len(d) == 11 && d[0] == '8': // Россия и Казахстан пишут через 8
			return "+7" + d[1:]
		case strings.HasPrefix(m, "+") && len(d) >= 11 && len(d) <= 15, len(d) == 11 && d[0] == '7':
			return "+" + d
		}
	}
	return ""
}

// Price приводит цену, где миллионы и тысячи написаны отдельно, к обычной сумме.
// Остальное не трогает: её разбирают приложение и мини-апп.
func Price(s string) string {
	m := mlnRe.FindStringSubmatch(strings.TrimSpace(s))
	if m == nil {
		return s
	}
	mln, _ := strconv.Atoi(m[1])
	th, _ := strconv.Atoi(m[2])
	if mln == 0 || th < 100 {
		return s
	}
	n := strconv.Itoa(mln*1000 + th)
	return n[:len(n)-3] + " " + n[len(n)-3:] + " 000 сум"
}

func digits(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, s)
}
