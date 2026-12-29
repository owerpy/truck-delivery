package board

import (
	"os"
	"strconv"
	"strings"
)

// Цена в объявлениях — свободный текст: «750$», «5 млн сум», «договорная».
// Чтобы сравнивать варианты маршрута, нужна одна числовая величина.
// Разбираем при чтении, а не при сохранении: так работают и уже накопленные
// объявления, и правила парсинга живут в одном месте.

// Currency — валюта цены.
type Currency string

const (
	CurrencyUSD Currency = "USD"
	CurrencyUZS Currency = "UZS"
	CurrencyRUB Currency = "RUB"
	CurrencyKZT Currency = "KZT"
)

// Price — разобранная цена. Amount == 0 означает, что цену распознать
// не удалось (например, «договорная») — такое плечо в сумму не идёт.
type Price struct {
	Amount   float64
	Currency Currency
	Raw      string
}

func (p Price) Known() bool { return p.Amount > 0 && p.Currency != "" }

// rate — сколько единиц валюты в одном долларе. Курсы меняются, поэтому
// задаются переменными окружения; значения по умолчанию — ориентир,
// и суммы в ответе всегда помечены как приблизительные.
func rate(c Currency) float64 {
	env := func(key string, def float64) float64 {
		if v := strings.TrimSpace(os.Getenv(key)); v != "" {
			if f, err := strconv.ParseFloat(v, 64); err == nil && f > 0 {
				return f
			}
		}
		return def
	}
	switch c {
	case CurrencyUSD:
		return 1
	case CurrencyUZS:
		return env("RATE_USD_UZS", 12600)
	case CurrencyRUB:
		return env("RATE_USD_RUB", 95)
	case CurrencyKZT:
		return env("RATE_USD_KZT", 500)
	}
	return 0
}

// USD — цена в долларах для сравнения вариантов.
func (p Price) USD() float64 {
	r := rate(p.Currency)
	if !p.Known() || r <= 0 {
		return 0
	}
	return p.Amount / r
}

// маркеры валют в том виде, как их пишут в объявлениях
var currencyMarks = []struct {
	Cur   Currency
	Words []string
}{
	{CurrencyUSD, []string{"$", "usd", "dollar", "доллар", "долар", "у.е", "ye"}},
	{CurrencyUZS, []string{"сум", "so'm", "soʻm", "som", "soum", "uzs", "сўм"}},
	{CurrencyRUB, []string{"руб", "rub", "₽", "rossiya puli"}},
	{CurrencyKZT, []string{"тенге", "tenge", "kzt", "теңге"}},
}

// множители: «5 млн сум» → 5 000 000
var multipliers = []struct {
	Words []string
	Mul   float64
}{
	{[]string{"млн", "mln", "million", "миллион"}, 1e6},
	{[]string{"тыс", "ming", "тысяч", "ths"}, 1e3},
}

// ParsePrice разбирает текст цены. Валюта обязательна: голое число
// («8.500») в объявлениях значит что угодно, и угадывать его опаснее,
// чем признать цену неизвестной.
func ParsePrice(raw string) Price {
	t := strings.ToLower(strings.TrimSpace(raw))
	if t == "" || strings.Contains(t, "/кг") { // "300 сум/кг" – не цена рейса
		return Price{Raw: raw}
	}

	cur := Currency("")
	for _, m := range currencyMarks {
		for _, w := range m.Words {
			if strings.Contains(t, w) {
				cur = m.Cur
				break
			}
		}
		if cur != "" {
			break
		}
	}
	if cur == "" {
		return Price{Raw: raw}
	}

	mul := 1.0
	for _, m := range multipliers {
		for _, w := range m.Words {
			if strings.Contains(t, w) {
				mul = m.Mul
				break
			}
		}
		if mul != 1 {
			break
		}
	}

	amount := firstNumber(t)
	if amount <= 0 {
		return Price{Raw: raw}
	}
	return Price{Amount: amount * mul, Currency: cur, Raw: raw}
}

// firstNumber достаёт первое число, разбираясь с разделителями:
// «5 000 000», «5.000.000», «1,500» — тысячи; «2,5», «2.5» — дробь.
func firstNumber(t string) float64 {
	runes := []rune(t)
	i := 0
	for i < len(runes) && !isDigit(runes[i]) {
		i++
	}
	if i == len(runes) {
		return 0
	}
	var b strings.Builder
	for ; i < len(runes); i++ {
		r := runes[i]
		if isDigit(r) || r == '.' || r == ',' || r == ' ' || r == '\u00a0' {
			b.WriteRune(r)
			continue
		}
		break
	}
	s := strings.Trim(b.String(), " .,\u00a0")
	if s == "" {
		return 0
	}
	s = strings.NewReplacer(" ", "", "\u00a0", "").Replace(s)

	lastDot, lastComma := strings.LastIndex(s, "."), strings.LastIndex(s, ",")
	pos := lastDot
	if lastComma > pos {
		pos = lastComma
	}
	if pos >= 0 {
		clean := strings.NewReplacer(".", "", ",", "")
		if len(s)-pos-1 == 3 {
			// группа ровно из трёх цифр — разделитель тысяч
			s = clean.Replace(s)
		} else {
			// иначе дробная часть
			s = clean.Replace(s[:pos]) + "." + clean.Replace(s[pos+1:])
		}
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0
	}
	return f
}

func isDigit(r rune) bool { return r >= '0' && r <= '9' }
