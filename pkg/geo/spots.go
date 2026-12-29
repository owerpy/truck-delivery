package geo

import "strings"

// Spot – место в тексте объявления: область, район и чем оно служит, "откуда" или "куда".
type Spot struct {
	Region, Country string // область или зарубежное место и код страны
	Ru, Uz          string // район или город, если он точнее области; иначе пусто
	From, To        bool
	Line            int  // номер непустой строки
	arrow           bool // перед местом стрелка или тире после другого места
	first, last     int  // номера слов
	center          bool
	state           bool
}

// Same – одно и то же место: и область, и район.
func (s Spot) Same(o Spot) bool { return s.Region == o.Region && s.Ru == o.Ru }

// Valley – "водий": Ферганская долина без города.
const Valley = "Ферганская долина"

// Spots – все места текста по порядку. Область и её район рядом – одно место:
// "ANDIJON BULOQBOSHIDAN" – это Булакбаши, Андижан.
func Spots(text string) []Spot {
	ts := tokens(text)
	line := make([]int, len(ts))
	n := 0
	for i, t := range ts {
		if i > 0 && strings.Contains(t.sep, "\n") {
			n++
		}
		line[i] = n
	}
	var out []Spot
	prevEnd := -2
	for i := 0; i < len(ts); i++ {
		s := Spot{Line: line[i], first: i}
		end, vague := i, false
		p, r, ours := find(ts[i].key)
		if fp, isFar := far(ts[i].key); isFar && (!ours || p.vague) {
			s.Region, s.Country, s.state = fp.region(), fp.code, !fp.city
			if s.Region != fp.name && fp.name != "Питер" && fp.name != "Чимкент" {
				s.Ru, s.Uz = fp.name, Latin(fp.name)
			}
			r = caseOf(ts[i].key)
		} else if ours {
			s.Region, s.Country, s.center, vague = p.region, "UZ", p.center, p.vague
			if !p.center {
				s.Ru, s.Uz = p.ru, p.uz
			}
		} else if strings.HasPrefix(ts[i].key, "vodiy") {
			s.Region, s.Country, s.state = Valley, "UZ", true
			r = caseOf(ts[i].key)
		} else if !strings.HasPrefix(ts[i].key, "uzbekist") && !strings.HasPrefix(ts[i].key, "ozbekist") {
			continue
		}
		named := false
		if i+1 < len(ts) && !strings.ContainsAny(ts[i+1].sep, "\n,") {
			if dr, is := district(ts[i+1].key); is {
				end, named = i+1, true
				if r == roleNone {
					r = dr
				}
			}
		}
		if r == roleNone && end+1 < len(ts) && ts[end+1].sep != "" && strings.TrimSpace(ts[end+1].sep) == "" && !strings.Contains(ts[end+1].sep, "\n") {
			switch ts[end+1].key {
			case "dan":
				r, end = roleFrom, end+1
			case "ga", "gacha":
				r, end = roleTo, end+1
			}
		}
		if r == roleNone && i > 0 {
			switch ts[i-1].key {
			case "iz", "ot", "s":
				r = roleFrom
			case "v", "do", "na":
				r = roleTo
			}
		}
		if !ours && s.Region == "" {
			s.Region, s.Country, s.state = "Узбекистан", "UZ", true
			r = caseOf(ts[i].key)
		}
		near := prevEnd == i-1
		k := len(out) - 1
		s.arrow = near && strings.ContainsAny(ts[i].sep, arrows)
		// "Kitob" – и книга, и город: верим только в паре или с падежом
		if vague && r == roleNone && !named && !s.arrow && !nextArrow(ts, end) && !(near && k >= 0 && out[k].center && out[k].Region == s.Region) {
			continue
		}
		s.From, s.To, s.last = r == roleFrom, r == roleTo, end
		// "Нукус / Чимбой → Наманган": два района на выбор – берём первый
		if k >= 0 && near && strings.TrimSpace(ts[i].sep) == "/" && out[k].Region == s.Region && out[k].Ru != "" && nextArrow2(ts, end) {
			out[k].last, prevEnd, i = end, end, end
			continue
		}
		// "откуда" уже названо: "Namangandan Toshkent Yangiyo‘lga" – Янгиюль, а не второй маршрут
		if k >= 0 && near && merge(&out[k], s, k > 0 && out[k-1].From) {
			prevEnd, i = end, end
			continue
		}
		out = append(out, s)
		prevEnd, i = end, end
	}
	return out
}

func nextArrow(ts []token, i int) bool {
	if i+1 >= len(ts) || !strings.ContainsAny(ts[i+1].sep, arrows) {
		return false
	}
	_, _, ok := find(ts[i+1].key)
	return ok
}

// nextArrow2 – дальше стоит стрелка и ещё одно место.
func nextArrow2(ts []token, i int) bool {
	if nextArrow(ts, i) {
		return true
	}
	return i+1 < len(ts) && strings.ContainsAny(ts[i+1].sep, "→➡⇒⟶➔➜➝>-–—")
}

// caseOf – падеж незнакомого справочнику слова: "Moskvadan", "Минскка".
func caseOf(word string) role {
	for _, x := range suffixes {
		if len(word) > len(x.s)+3 && len(x.s) > 2 && x.s != "tan" && strings.HasSuffix(word, x.s) {
			return x.r
		}
	}
	if strings.HasSuffix(word, "ga") && len(word) > 6 || strings.HasSuffix(word, "ka") && len(word) > 6 {
		return roleTo
	}
	return roleNone
}

// merge склеивает соседние слова об одном месте: "Buxoro Kogondan", "Хоразм (Урганч)",
// "Беларусь Минск", "Vodiy Qo‘qonga".
func merge(a *Spot, b Spot, started bool) bool {
	if b.arrow || a.From || a.To {
		return false
	}
	if b.To && !started && a.Region != b.Region && a.Country == "UZ" && !a.state { // "Тошкент Пискентга"
		return false
	}
	joinState := a.state && (a.Country == b.Country && !b.state && a.Region != Valley || a.Region == Valley && valley[b.Region])
	backState := b.state && !a.state && a.Country == b.Country && b.Region != Valley
	same := sameArea(a.Region, b.Region) && (a.center || b.center) && a.Country == "UZ" && b.Country == "UZ"
	switch {
	case joinState, same && a.center:
		a.Region, a.Country, a.center, a.state = b.Region, b.Country, b.center, b.state
		if b.Ru != "" || joinState {
			a.Ru, a.Uz = b.Ru, b.Uz
		}
	case same, backState:
	default:
		return false
	}
	a.From, a.To, a.last, a.Line = b.From, b.To, b.last, max(a.Line, b.Line)
	return true
}

var valley = map[string]bool{"Фергана": true, "Андижан": true, "Наманган": true}

// Pair – маршрут из двух соседних мест.
type Pair struct {
	From, To    Spot
	first, last int // строки
}

// Lines – строки, которые занимает маршрут.
func (p Pair) Lines() (int, int) { return p.first, p.last }

// Pairs – маршруты текста по порядку. "Toshkent → Samarqand → Toshkent" – один маршрут:
// туда и обратно. Повтор того же маршрута ниже по тексту не считаем.
func Pairs(text string) []Pair {
	ss := Spots(text)
	var out []Pair
	for i := 0; i+1 < len(ss); i++ {
		a, b := ss[i], ss[i+1]
		if a.Same(b) || b.Line-a.Line > 1 || a.To && !b.From || b.From && !a.To {
			continue
		}
		if a.To && b.From { // "Buxoroga Navoiydan"
			a, b = b, a
		}
		p := Pair{From: a, To: b, first: ss[i].Line, last: ss[i+1].Line}
		i++
		for i+1 < len(ss) && ss[i+1].arrow && ss[i+1].Line == ss[i].Line {
			i++
		}
		known := false
		for _, q := range out {
			known = known || q.From.Region == p.From.Region && q.To.Region == p.To.Region && (q.From.Ru == p.From.Ru || p.From.Ru == "" || q.From.Ru == "") && (q.To.Ru == p.To.Ru || p.To.Ru == "" || q.To.Ru == "")
		}
		if !known {
			out = append(out, p)
		}
	}
	return out
}

// Districts – районы для маршрута, который уже разобран по областям: их показываем
// под областью. Пусто – в тексте район не назван или их несколько на выбор.
func Districts(from, to, text string) (a, b Spot) {
	ps := Pairs(text)
	for _, p := range ps {
		if sameArea(p.From.Region, from) && sameArea(p.To.Region, to) {
			return p.From, p.To
		}
	}
	for _, s := range Spots(text) {
		if a.Ru == "" && s.Ru != "" && !s.To && sameArea(s.Region, from) && from != to {
			a = s
		}
		if b.Ru == "" && s.Ru != "" && !s.From && sameArea(s.Region, to) && from != to {
			b = s
		}
	}
	return a, b
}

// HasWord – есть ли в строке слово: такие строки и считает Line.
func HasWord(line string) bool { return len(tokens(line)) > 0 }
