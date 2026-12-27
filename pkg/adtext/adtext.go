// Package adtext убирает из объявления след канала, откуда его взяли: ссылки,
// @ник и подпись канала. Телефон, ник автора и сам текст остаются как были.
package adtext

import (
	"regexp"
	"strings"
	"unicode"
)

// Source — что известно о каналах доски и об авторе.
type Source struct {
	Names  []string // @ники и названия каналов
	Author string   // ник автора, его не трогаем
}

var (
	mdLink  = regexp.MustCompile(`\[([^\]\n]*)\]\((?:https?://|t\.me/|tg://)[^)\s]*\)`)
	link    = regexp.MustCompile(`(?i)(?:https?://|tg://|www\.|(?:t|telegram)\.(?:me|dog)/)\S+`)
	mention = regexp.MustCompile(`@[A-Za-z0-9_]{3,}`)
	spaces  = regexp.MustCompile(`[ \t]{2,}`)
	blanks  = regexp.MustCompile(`\n{3,}`)
)

// Nick приводит "@Name", "t.me/Name" и "https://t.me/Name" к виду "name".
func Nick(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	for _, p := range []string{"https://", "http://", "telegram.me/", "t.me/", "@"} {
		s = strings.TrimPrefix(s, p)
	}
	return strings.TrimRight(s, "/")
}

// Author — ник автора, если это правда человек, а не канал и не бот. Иначе "".
func Author(nick string, channels []string) string {
	n := Nick(nick)
	if n == "" || strings.HasSuffix(n, "bot") {
		return ""
	}
	for _, c := range channels {
		if Nick(c) == n {
			return ""
		}
	}
	return nick
}

// Clean — текст объявления без следов канала.
func Clean(text string, src Source) string {
	author := Nick(src.Author)
	names := map[string]bool{}
	for _, n := range src.Names {
		if k := letters(Nick(n)); len([]rune(k)) >= 4 {
			names[k] = true
		}
	}
	var out []string
	for _, line := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		if strings.TrimSpace(line) == "" {
			out = append(out, "")
			continue
		}
		cut, changed := strip(line, author)
		key := letters(cut)
		switch {
		case names[letters(line)] || names[key]: // строка – только название канала
			continue
		case promo(cut) && !HasPhone(cut): // "Наш канал: …", "Obuna bo‘ling"
			continue
		case changed && !meaningful(cut): // от строки осталась подпись к ссылке
			continue
		}
		if changed {
			cut = strings.TrimRight(spaces.ReplaceAllString(cut, " "), " \t|,;:–—-👉➡️🔗📢")
			cut = strings.TrimLeft(cut, " \t|,;:")
		}
		out = append(out, cut)
	}
	return strings.TrimSpace(blanks.ReplaceAllString(strings.Join(out, "\n"), "\n\n"))
}

// strip вырезает ссылки и чужие ники из одной строки.
func strip(line, author string) (string, bool) {
	keep := func(s string) string {
		if author != "" && Nick(strings.TrimRight(s, ".,;:!?)")) == author {
			return "@" + author
		}
		return ""
	}
	res := mdLink.ReplaceAllStringFunc(line, func(m string) string {
		p := mdLink.FindStringSubmatch(m)[1]
		if HasPhone(p) {
			return p
		}
		return ""
	})
	res = link.ReplaceAllStringFunc(res, keep)
	// "cargo@mail.ru" – почта, а "901234567@kanal" – номер и приклеенный к нему ник
	var b strings.Builder
	last := 0
	for _, m := range mention.FindAllStringIndex(res, -1) {
		if m[0] > 0 && isWord(res[m[0]-1]) && m[1]+1 < len(res) && res[m[1]] == '.' && isWord(res[m[1]+1]) {
			continue
		}
		if author != "" && strings.EqualFold(res[m[0]+1:m[1]], author) {
			continue
		}
		b.WriteString(res[last:m[0]])
		last = m[1]
	}
	b.WriteString(res[last:])
	res = b.String()
	return res, res != line
}

func isWord(c byte) bool {
	return c == '_' || c == '.' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

// letters – только буквы и цифры в нижнем регистре: так "📦 Fura_putak N1" и "fura putak n1" совпадут.
func letters(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, s)
}

// HasPhone — есть ли в тексте телефон: девять цифр подряд, не считая пробелов и дефисов.
func HasPhone(s string) bool {
	n := 0
	for _, r := range s {
		switch {
		case unicode.IsDigit(r):
			if n++; n >= 9 {
				return true
			}
		case strings.ContainsRune(" +-()\u00a0.", r):
		default:
			n = 0
		}
	}
	return false
}

// promo – строка зовёт в канал. "Канализация" и "канальный швеллер" – это груз.
func promo(s string) bool {
	for _, w := range strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return !unicode.IsLetter(r) && !strings.ContainsRune("'‘’ʻ`", r)
	}) {
		switch w {
		case "канал", "канала", "канале", "каналу", "каналы", "каналимиз", "каналимизга", "каналга", "каналда",
			"kanal", "kanali", "kanalda", "kanalga", "kanalimiz", "kanalimizga", "kanalimizda",
			"подписывайтесь", "подписывайся", "подпишись", "подпишитесь", "obuna", "обуна",
			"guruhimiz", "guruhimizga", "гуруҳимиз", "гурухимиз":
			return true
		}
	}
	return false
}

// meaningful – остался ли в строке смысл после вырезанной ссылки.
func meaningful(s string) bool {
	if HasPhone(s) {
		return true
	}
	words := 0
	for _, w := range strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		switch w {
		case "telegram", "телеграм", "телеграмм", "tg", "тг", "группа", "группе", "guruh", "гуруҳ", "наш", "наша", "bizning", "бизнинг",
			"link", "ссылка", "bot", "бот", "admin", "админ", "реклама", "reklama", "источник", "manba":
		default:
			words++
		}
	}
	return words > 0
}
