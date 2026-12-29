// Package adparse достаёт из текста объявления то, что ИИ потерял или перепутал:
// несколько грузов в одном посте, груз, вес, цену, машину. Без ИИ и без базы.
package adparse

import (
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/truck-delivery/platform/pkg/adtext"
	"github.com/truck-delivery/platform/pkg/geo"
)

var phones = regexp.MustCompile(`\+?\d(?:[ ()\x{a0}.\-]{0,2}\d){8,14}`)

// Part – один груз из поста.
type Part struct {
	Text  string
	Route geo.Pair
	Phone string
}

// Split делит пост на грузы. Меньше двух маршрутов – nil: делить нечего.
// Новый груз начинается, когда после маршрута шло описание, а потом снова маршрут.
func Split(text string) []Part {
	pairs := geo.Pairs(text)
	if len(pairs) < 2 {
		return nil
	}
	// geo считает только строки со словами, а телефон отдельной строкой нам тоже нужен
	raw := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	at := []int{}
	for i, l := range raw {
		if geo.HasWord(l) {
			at = append(at, i)
		}
	}
	type cut struct {
		line int
		pair geo.Pair
	}
	cuts := []cut{{0, pairs[0]}} // первый груз – с самого начала поста
	_, prevLast := pairs[0].Lines()
	for _, p := range pairs[1:] {
		first, last := p.Lines()
		if first > prevLast+1 && first < len(at) {
			cuts = append(cuts, cut{at[first], p})
		}
		prevLast = last
	}
	if len(cuts) < 2 {
		return nil
	}
	out := make([]Part, len(cuts))
	for i, c := range cuts {
		end := len(raw)
		if i+1 < len(cuts) {
			end = cuts[i+1].line
		}
		t := strings.Join(raw[c.line:end], "\n")
		out[i] = Part{Text: strings.TrimSpace(t), Route: c.pair, Phone: adtext.Phone(t)}
	}
	// Номер один на все грузы: берём ближайший ниже, потом выше.
	for i := range out {
		for j := i + 1; out[i].Phone == "" && j < len(out); j++ {
			out[i].Phone = adtext.Phone(out[j].Text)
		}
		for j := i - 1; out[i].Phone == "" && j >= 0; j-- {
			out[i].Phone = adtext.Phone(out[j].Text)
		}
	}
	return out
}

// Own – текст первого груза, если их в посте несколько, иначе весь текст.
func Own(text string) string {
	if p := Split(text); p != nil {
		return p[0].Text
	}
	return text
}

var (
	offers = []*regexp.Regexp{
		regexp.MustCompile(`(?i)(?:yuk|юк|йук)\s+(?:olam|olib ketam|olaman|олам|оламиз|kerak\b|керак(?:[^\p{L}]|$)|bo.?[ls]+a|бўлса|булса)`),
		regexp.MustCompile(`(?i)(?:bo.?sh|бўш|буш|bosh)\s+(?:isuz|исуз|labo|лабо|mashin|машин|moshin|мошин|tral|трал|fura|фура|tent|тент|ref|реф|gazel|газел|kamaz|камаз)`),
		regexp.MustCompile(`(?i)(?:mashina\p{L}*|машина\p{L}*|tent|тент|ref|реф|fura|фура|labo|лабо|isuz\p{L}*|исуз\p{L}*|kamaz|камаз|gazel\p{L}*|газел\p{L}*)\s+(?:bo.?sh|бўш|буш|bosh)(?:[^\p{L}]|$)`),
		regexp.MustCompile(`(?i)есть\s+(?:свободн\p{L}*\s+)?(?:реф|тент|фура|машина|место|исузу|трал)`),
		regexp.MustCompile(`(?i)ищ(?:ем|у)\s+(?:попутн\p{L}*\s+)?груз|нужен груз|возьм(?:у|ем|ём)\s+груз`),
		regexp.MustCompile(`(?i)men\s+logist|мен\s+логист|я\s+логист|mashina\s+topib\s+ber`),
	}
	wants = regexp.MustCompile(`(?i)(?:yuk|юк|йук)\s+bor(?:[^\p{L}]|$)|(?:yuk|юк|йук)\s+бор(?:[^\p{L}]|$)|(?:mashina|moshina|машина|мошина|fura|фура|tent|тент|isuz\p{L}|исуз\p{L}|labo|лабо)\s+(?:kerak|kere|kk|керак|кере|кк)(?:[^\p{L}]|$)|груз готов|нуж(?:ен|на|но)\s+(?:тент|реф|фура|машина)`)
)

var (
	hasTruck = regexp.MustCompile(`(?i)(?:^|[^\p{L}])(?:tent|тент|ref|реф|fura|фура|isuz\p{L}*|исуз\p{L}*|labo|лабо|kamaz|камаз|mashina|машина|moshina|мошина)\s+(?:bor|бор)(?:[^\p{L}]|$)`)
	needs    = regexp.MustCompile(`(?i)yuk|юк|йук|груз|ker|кер|(?:^|[^\p{L}])(?:kk|кк)(?:[^\p{L}]|$)|нуж|ортил|ortil|тонн|tonn`)
)

// IsOffer – это не груз, а свободная машина или логист: водителю звонить туда незачем.
func IsOffer(text string) bool {
	// "Гурландан Тошкентга tent bor" – есть машина, а груза в тексте нет
	if hasTruck.MatchString(text) && !needs.MatchString(text) && len(known(phones.ReplaceAllString(text, " "))) == 0 {
		return true
	}
	if !anyMatch(offers, text) {
		return false
	}
	// "20 tonnali ref bor yuk olamiz" – машина; "yuk bor … yuk bo‘lsa" – сомневаемся и оставляем
	return !wants.MatchString(text) || offers[5].MatchString(text)
}

func anyMatch(rs []*regexp.Regexp, s string) bool {
	for _, r := range rs {
		if r.MatchString(s) {
			return true
		}
	}
	return false
}

var bare = regexp.MustCompile(`(?i)(?:вес|vazn|вазн|og.?irligi|оғирлиги|огирлиги)\S*[ \t]*:?[ \t]*(?:до )?(\d{1,2}(?:[.,]\d{1,2})?)[ \t]*(?:\n|$)`)

const num = `\d{1,3}(?:[.,]\d{1,3})?`

var (
	tons = regexp.MustCompile(`(?i)(` + num + `)(?:\s*(?:-|–|—|/|\.\.\.?|yoki|ёки|еки|дан|dan)\s*(` + num + `)|\s*\.\s+(\d{2}))?\s*[-.±]*\s*(tonn\p{L}*|to.?nna\p{L}*|тонн\p{L}*|тонa|тон\p{L}?|ton\p{L}?|tn|тн|т|t)(?:[^\p{L}\d]|$)`)
	kilo = regexp.MustCompile(`(?i)(\d{1,2}[ .]\d{3}|\d{2,5})\s*(?:-|–)?\s*(\d{2,5})?\s*(?:кг|kg)(?:[^\p{L}]|$)`)
	mach = regexp.MustCompile(`(?i)isuz|исуз|isizu|исизу|faw|фав|fura\s|фура\s|kamaz|камаз|присеп|прицеп|mashina|машина|moshina|мошина|transport|транспорт`)
	wlab = regexp.MustCompile(`(?i)og.?irli|оғирли|огирли|вес|vazn|вазн|hajm`)
)

// maxLoad – больше в одну машину не грузят: "400 тонна" – это весь товар, а не рейс.
const maxLoad = 45_000

// Weight – вес груза в килограммах, 0 – не назван. "10 tonnali isuzi kerak" – про машину, не про груз.
func Weight(text string) float64 {
	best, rank := 0.0, 0
	for _, line := range strings.Split(phones.ReplaceAllString(text, " ☎ "), "\n") {
		label := wlab.MatchString(line)
		for _, m := range tons.FindAllStringSubmatch(line, -1) {
			unit := strings.ToLower(m[4])
			if strings.HasSuffix(unit, "li") || strings.HasSuffix(unit, "lik") || strings.HasSuffix(unit, "ли") || strings.HasSuffix(unit, "лик") {
				continue
			}
			kg := math.Max(ton(m[1]), math.Max(number(m[2]), number(m[3]))) * 1000
			r := 2
			switch {
			case label:
				r = 3
			case mach.MatchString(line) && !strings.Contains(strings.ToLower(line), "yuk") && !strings.Contains(strings.ToLower(line), "юк"):
				continue // "Присеп 10 тн", "5t isuzu kerak" – про машину
			}
			if kg > 0 && kg <= maxLoad && r > rank {
				best, rank = kg, r
			}
		}
		for _, m := range kilo.FindAllStringSubmatch(line, -1) {
			kg := math.Max(number(strings.NewReplacer(" ", "", ".", "").Replace(m[1])), number(m[2]))
			if kg > 0 && kg <= maxLoad && 2 > rank {
				best, rank = kg, 2
			}
		}
	}
	if best == 0 { // "Вес: 23"
		if m := bare.FindStringSubmatch(text); m != nil && ton(m[1]) <= 45 {
			best = ton(m[1]) * 1000
		}
	}
	return best
}

// FixWeight сверяет вес от ИИ с текстом: числа в тексте нет или оно про машину
// ("10 tonnali isuzi kerak") – берём то, что нашли сами.
func FixWeight(text string, ai float64) float64 {
	own := Weight(text)
	if ai <= 0 || ai == own {
		return own
	}
	t := strings.ReplaceAll(phones.ReplaceAllString(text, " ☎ "), ",", ".")
	for _, v := range []float64{ai / 1000, ai} {
		n := strconv.FormatFloat(v, 'f', -1, 64)
		for _, m := range regexp.MustCompile(`(?:^|[^\d.])`+regexp.QuoteMeta(n)+`(?:\.0+)?\s*(\p{L}*)`).FindAllStringSubmatch(t, -1) {
			unit := strings.ToLower(m[1])
			ours := strings.HasSuffix(unit, "li") || strings.HasSuffix(unit, "lik") || strings.HasSuffix(unit, "ли") || strings.HasSuffix(unit, "лик")
			if !ours && ton(n) == v && (own == 0 || strings.HasPrefix(unit, "t") || strings.HasPrefix(unit, "т") || strings.HasPrefix(unit, "k") || strings.HasPrefix(unit, "к")) {
				return ai
			}
		}
	}
	return own
}

// ton – "24.25" и "30,35" в чатах значит от 24 до 25 и от 30 до 35 тонн.
func ton(s string) float64 {
	s = strings.ReplaceAll(s, ",", ".")
	if a, b, ok := strings.Cut(s, "."); ok && len(a) == 2 && len(b) == 2 {
		x, _ := strconv.Atoi(a)
		y, _ := strconv.Atoi(b)
		if y > x && y-x <= 6 {
			return float64(y)
		}
	}
	return number(s)
}

func number(s string) float64 {
	f, _ := strconv.ParseFloat(strings.ReplaceAll(strings.TrimSpace(s), ",", "."), 64)
	return f
}

var (
	usd    = regexp.MustCompile(`(?i)(?:\$\s*(\d{1,2}[ .,]?\d{3}|\d{3,4})|(\d{1,2}[ .,]?\d{3}|\d{3,4})\s*(?:\$|usd|долл\p{L}*|dollar))`)
	mln    = regexp.MustCompile(`(?i)(\d{1,3}(?:[.,]\d{1,2})?)\s*(?:млн|mln|миллион\p{L}*|million|milyon|милион)\.?(?:\s*(\d{3})(?:\s*(?:ming|минг|тыс\p{L}*))?)?(?:[^\d]|$)`)
	sums   = regexp.MustCompile(`(?:^|[^\d.,])(\d{1,2}[ .,]?\d{3}[ .,]000)(?:[^\d]|$)`)
	perKg  = regexp.MustCompile(`(?i)(?:kilosi\p{L}*|килоси\p{L}*|кг|kg)\D{0,6}(\d{2,4})\s*(?:so.?m|сум|сўм|som)?|(\d{2,4})\s*(?:so.?m|сум|сўм|som)(?:dan|дан)?`)
	plabel = regexp.MustCompile(`(?i)(?:narx\p{L}*|narh\p{L}*|нарх\p{L}*|frax\p{L}*|фрахт\p{L}*|ставка|цена|оплата|💵|💰)[\s:–-]*(\d{1,2}[.,]\d{3}|\d{4})(?:[.,]?(?:\s|$)|[^\d.,])`)
	shortM = regexp.MustCompile(`(?i)(?:narx\p{L}*|narh\p{L}*|нарх\p{L}*|frax\p{L}*|фрахт\p{L}*|ставка|цена)[\s:–-]*(\d{1,2}(?:[.,]\d{1,2})?)\s*[mм](?:[^\p{L}\d]|$)`)
	digit  = regexp.MustCompile(`\d`)
)

// Price – цена за рейс или за килограмм. ai – что понял ИИ, abroad – рейс за границу:
// там "3900" – это доллары, а внутри страны "4.500" – четыре с половиной миллиона.
func Price(text, ai string, abroad bool) string {
	ai = strings.TrimSpace(ai)
	t := phones.ReplaceAllString(text, " ☎ ")
	if m := perKg.FindStringSubmatch(t); m != nil {
		n := number(m[1] + m[2])
		if n >= 50 && n < 2000 && (!digit.MatchString(ai) || number(digits(ai)) == n) {
			return strconv.Itoa(int(n)) + " сум/кг"
		}
	}
	if digit.MatchString(ai) && currency.MatchString(ai) {
		return ai
	}
	if m := usd.FindStringSubmatch(t); m != nil {
		return strings.NewReplacer(" ", "", ".", "", ",", "").Replace(m[1]+m[2]) + "$"
	}
	if m := mln.FindStringSubmatch(t); m != nil {
		return strings.TrimSpace(m[1] + " млн " + m[2])
	}
	if m := sums.FindStringSubmatch(t); m != nil {
		return group(digits(m[1])) + " сум"
	}
	if m := shortM.FindStringSubmatch(t); m != nil && !abroad { // "Narxi 7m"
		return m[1] + " млн"
	}
	if m := plabel.FindStringSubmatch(t); m != nil {
		d := digits(m[1])
		if abroad {
			return d + "$"
		}
		if n := number(d); n >= 1000 && n <= 40000 && strings.ContainsAny(m[1], ".,") {
			return group(d+"000") + " сум"
		}
	}
	return ai
}

var currency = regexp.MustCompile(`(?i)\$|usd|доллар|dollar|сум|сўм|so.?m|млн|mln|million|milyon|руб|₽|тенге|000`)

func digits(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, s)
}

func group(d string) string {
	out := ""
	for i, r := range d {
		if i > 0 && (len(d)-i)%3 == 0 {
			out += " "
		}
		out += string(r)
	}
	return out
}

var openBody = regexp.MustCompile(`(?i)шаланд|shaland|борт|bort|очи[қк]|очил|ochi[qkl]|открыт|площад|ploshad|plashat`)

var bodies = []struct {
	code string
	re   *regexp.Regexp
}{
	{"closed", regexp.MustCompile(`(?i)(?:^|[^\p{L}])(?:тент|tent)`)},
	{"refrigerator", regexp.MustCompile(`(?i)(?:^|[^\p{L}])(?:реф(?:[^\p{L}]|риж|\s|$)|ref(?:[^\p{L}]|rij|$)|изотерм|izoterm)`)},
	{"samosval", regexp.MustCompile(`(?i)(?:^|[^\p{L}])(?:самосвал|samosval|тонар|танар|tonar|tanar)`)},
}

var (
	fura     = regexp.MustCompile(`(?i)(?:^|[^\p{L}])(?:fur+a|фур+а|фуры)`)
	isuzu    = regexp.MustCompile(`(?i)(?:^|[^\p{L}])(?:isuz|исуз|isizu|исизу|іsuz)`)
	bigIsuzu = regexp.MustCompile(`(?i)(?:катта|katta)\s+(?:isuz|исуз|isizu|исизу)|10\s*(?:-|–)?\s*(?:t|т|tonna\p{L}*|тонна\p{L}*|тн)\s+(?:isuz|исуз|isizu|исизу)|(?:isuz\p{L}*|исуз\p{L}*)\s+10\s*(?:t|т)`)
)

// Vehicle уточняет кузов: cur – что уже выбрано по списку машин из админки.
// "Тент или реф" – оба подходят, показываем тент, а второй отдаёт Bodies.
func Vehicle(text, cur string, kg float64) string {
	bs := Bodies(text)
	switch {
	case len(bs) > 1 && !contains(bs, cur) && (cur == "" || cur == "open"), len(bs) == 1 && cur == "":
		return bs[0]
	case cur == "" && isuzu.MatchString(text), cur == "isuzu_5" || cur == "isuzu_10":
		if kg > 5500 || bigIsuzu.MatchString(text) {
			return "isuzu_10"
		}
		return "isuzu_5"
	case (cur == "" || cur == "open" && !openBody.MatchString(text)) && fura.MatchString(text):
		return "closed"
	}
	return cur
}

// Bodies – все кузова, которые подходят владельцу: "тент ёки реф".
func Bodies(text string) []string {
	var out []string
	for _, b := range bodies {
		if b.re.MatchString(text) {
			out = append(out, b.code)
		}
	}
	return out
}

func contains(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}
