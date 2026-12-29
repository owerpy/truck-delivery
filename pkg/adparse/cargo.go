package adparse

import (
	"regexp"
	"strings"
	"unicode"

	"github.com/truck-delivery/platform/pkg/geo"
)

// Что возят: название на экране (по-русски и по-узбекски) и как это пишут в чатах.
// Слово ищем целиком, узбекские падежи отбрасываем; "+" – два слова подряд.
var goods = []struct{ ru, uz, words string }{
	{"Шифер", "Shifer", "шифер shifer shifr шифр"},
	{"Профнастил", "Profnastil", "профнастил profnastil"},
	{"Металлолом", "Metallom", "металлолом metalom metallom металолом"},
	{"Металл в рулонах", "Rulon metall", "метал+рулон металл+рулон"},
	{"Металлопрофиль", "Temir profil", "temir+profil темир+профил профиль пирофил pirofil"},
	{"Арматура", "Armatura", "арматура armatura"},
	{"Трубы", "Quvur", "труба трубы turba quvur kuvur"},
	{"Рейка", "Reyka", "рейка reyka"},
	{"Металл", "Metall", "металл metal temir темир"},
	{"Цемент", "Sement", "цемент sement tsement"},
	{"Газоблок", "Gazoblok", "газоблок газаблок gazoblok gazablok"},
	{"Кирпич", "G‘isht", "кирпич g'isht ғишт gisht"},
	{"Блоки", "Bloklar", "alistira+blok блоки"},
	{"Бетононасос", "Beton nasos", "бетононасос beton+nasos бетон+насос"},
	{"Бетонные столбы", "Beton ustun", "бетон+столб beton+stalba beton+stolba"},
	{"Кафель", "Kafel", "кафель kafel плитка"},
	{"Стекло", "Shisha", "стекло oyna"},
	{"Стеклобой", "Shisha sinig‘i", "shisha+siniq шиша+синик"},
	{"Доска", "Taxta", "доска taxta тахта"},
	{"Пиломатериалы", "Yog‘och", "пиломатериалы пиломатериал yog'och ёғоч"},
	{"Тополь", "Terak", "terak терак"},
	{"Фанера", "Fanera", "фанера fanera дсп лдсп мдф"},
	{"Песок", "Qum", "песок"},
	{"Щебень", "Shag‘al", "щебень sheben shag'al"},
	{"Уголь", "Ko‘mir", "уголь ko'mir кўмир кумир kumir"},
	{"Кокс", "Koks", "кокс"},
	{"Битум", "Bitum", "битум bitum"},
	{"Гранула", "Granula", "гранула гранулы granula"},
	{"Полимеры", "Polimer", "полимер полимерные polimer"},
	{"Удобрения", "O‘g‘it", "удобрение удобрения o'g'it селитра selitra карбамид karbamid"},
	{"Сода", "Soda", "сода soda"},
	{"Пряжа", "Ip kalava", "пряжа pryaja ип+калава"},
	{"Текстиль", "Tekstil", "текстиль текстил tekstil"},
	{"Ткань", "Mato", "ткань mato мато"},
	{"Одежда", "Kiyim", "одежда kiyim кийим"},
	{"Обувь", "Oyoq kiyim", "обувь обуф obuf obuv oyoq+kiyim"},
	{"Семена хлопка", "Chigit", "чигит chigit"},
	{"Хлопок", "Paxta", "хлопок paxta+tola"},
	{"Шелуха хлопка", "Shulxa", "шулха shulxa shuluxa чаноқ chanoq шелуха"},
	{"Шрот", "Shrot", "шрот shrot kunjara кунжара"},
	{"Силос", "Silos", "силос silos selos"},
	{"Сено", "Pichan", "сено somon beda сомон"},
	{"Отруби", "Kepak", "отруби kepak кепак"},
	{"Корм", "Yem", "yem ем комбикорм"},
	{"Мука", "Un", "мука un ун"},
	{"Пшеница", "Bug‘doy", "пшеница bug'doy буғдой бугдой"},
	{"Рис", "Guruch", "рис guruch гуруч гурч"},
	{"Кукуруза", "Makkajo‘xori", "кукуруза makkajo'xori makka+jo'xori"},
	{"Ячмень", "Arpa", "ячмень arpa арпа"},
	{"Сахар", "Shakar", "сахар shakar шакар"},
	{"Соль", "Tuz", "соль tuz туз"},
	{"Картофель", "Kartoshka", "картофель картошка kartoshka"},
	{"Лук", "Piyoz", "лук piyoz пиёз пиез пийоз"},
	{"Морковь", "Sabzi", "морковь sabzi сабзи"},
	{"Капуста", "Karam", "капуста karam"},
	{"Помидоры", "Pomidor", "помидоры помидор pomidor"},
	{"Огурцы", "Bodring", "огурцы bodring бодринг"},
	{"Дыни", "Qovun", "дыни дыня qovun қовун"},
	{"Арбузы", "Tarvuz", "арбузы арбуз tarvuz тарвуз"},
	{"Хурма", "Xurmo", "хурма хурмо xurmo xurma"},
	{"Мандарины", "Mandarin", "мандарин мандарины mandarin"},
	{"Бананы", "Banan", "банан бананы banan"},
	{"Виноград", "Uzum", "виноград uzum узум"},
	{"Яблоки", "Olma", "яблоки яблоко"},
	{"Изюм", "Mayiz", "изюм mayiz майиз"},
	{"Орехи", "Yong‘oq", "орех орехи yong'oq mag'iz мағиз"},
	{"Фрукты", "Meva", "фрукты meva мева мёва"},
	{"Зелень", "Ko‘kat", "зелень зелен ko'kat"},
	{"Яйца", "Tuxum", "яйца яйцо tuxum тухум"},
	{"Мясо", "Go‘sht", "мясо go'sht гўшт"},
	{"Масло", "Moy", "масло масла yog' ёғ"},
	{"Семечки", "Semechka", "семечки семечка semichka semechka pista"},
	{"Чипсы", "Chips", "чипсы chips"},
	{"Напитки", "Ichimlik", "напитки напиток napitka napitki напитка ichimlik pepsi пепси cola кола suv+yuk"},
	{"Продукты", "Oziq-ovqat", "продукты oziq+ovqat озик+овкат"},
	{"Сироп", "Qiyom", "сироп qiyom қиём"},
	{"Мебель", "Mebel", "мебель mebel мебел"},
	{"Бытовая техника", "Maishiy texnika", "бытовая+техника maishiy+texnika bitavoy+texnika битавой+техника битавой+техник"},
	{"Кухонные вещи", "Oshxona buyumlari", "кухонные+вещи кухонный+вешши кухонные+вешши oshxona+buyum"},
	{"Домашние вещи", "Uy ko‘chi", "uy+ko'ch уй+кўч домашние+вещи"},
	{"Медикаменты", "Dori-darmon", "медикаменты лекарства dori"},
	{"Бумага", "Qog‘oz", "бумага qog'oz қоғоз"},
	{"Макулатура", "Makulatura", "макулатура makulatura"},
	{"Картон", "Karton", "картон karton"},
	{"Электроды", "Elektrod", "электроды elektrod"},
	{"Генератор", "Generator", "генератор generator"},
	{"Трактор", "Traktor", "трактор traktor"},
	{"Экскаватор", "Ekskavator", "экскаватор ekskavator"},
	{"Ворота", "Darvoza", "ворота darvoza дарвоза"},
	{"Контейнер", "Konteyner", "контейнер konteyner kantiner kantener"},
	{"Стройматериалы", "Qurilish mollari", "стройматериалы stroymaterial"},
	{"Жгут акриловый", "Akril tola", "акриловый+жгут"},
	{"Жгут", "Jgut", "жгут"},
	{"Пряжа", "Ip", "ip ип"},
}

type good struct {
	i     int
	words []string
}

var goodsBy = func() map[string][]good {
	m := map[string][]good{}
	for i, g := range goods {
		for _, w := range strings.Fields(g.words) {
			var parts []string
			for _, p := range strings.Split(w, "+") {
				parts = append(parts, geo.Key(p))
			}
			m[parts[0]] = append(m[parts[0]], good{i, parts})
		}
	}
	return m
}()

func words(s string) []string {
	var out []string
	for _, w := range strings.FieldsFunc(s, func(r rune) bool { return !unicode.IsLetter(r) && !strings.ContainsRune("'‘’ʻʼ`´", r) }) {
		out = append(out, geo.Key(w))
	}
	return out
}

func sameWord(w, want string) bool {
	if w == want {
		return true
	}
	if len(want) < 4 {
		return false
	}
	for _, x := range []string{"li", "lar", "lari", "ni", "i", "si", "a", "u"} {
		if w == want+x {
			return true
		}
	}
	return false
}

// known – грузы из словаря, которые названы в тексте, по порядку.
func known(text string) []int {
	ws := words(text)
	var out []int
	seen := map[int]bool{}
	for i := 0; i < len(ws); i++ {
		if i+1 < len(ws) && strings.HasPrefix(ws[i+1], "baza") { // "Кола база" – это место
			continue
		}
		best, n := -1, 0
		for _, cut := range []string{ws[i], strings.TrimSuffix(ws[i], "li"), strings.TrimSuffix(ws[i], "i"), strings.TrimSuffix(ws[i], "lar"), strings.TrimSuffix(ws[i], "a"), strings.TrimSuffix(ws[i], "ni")} {
			for _, g := range goodsBy[cut] {
				if len(g.words) <= n || i+len(g.words) > len(ws) || !sameWord(ws[i], g.words[0]) {
					continue
				}
				ok := true
				for k := 1; k < len(g.words); k++ {
					ok = ok && (sameWord(ws[i+k], g.words[k]) || strings.HasPrefix(ws[i+k], g.words[k]))
				}
				if ok {
					best, n = g.i, len(g.words)
				}
			}
		}
		if best >= 0 {
			if !seen[best] {
				out = append(out, best)
				seen[best] = true
			}
			i += n - 1
		}
	}
	return out
}

var (
	cargoLabel = regexp.MustCompile(`(?im)(?:^|[^\p{L}])(?:груз|юк тури|yuk turi|юк|yuk)[ \t]*[:：–—-]+[ \t]*([^\n]{2,60})`)
	contLabel  = regexp.MustCompile(`(?i)пуст\S* контейнер|pustoy\s+kant`)
	notCargo   = regexp.MustCompile(`(?i)^(?:bar|bor|бар|бор)$|тент|tent|фура|fura|\bреф|\bref|isuz|исуз|мест|машин|mashin|готов|tayyor|тайёр|дополнит|догруз|qo.?shimcha|срочн|srochn|тяжел|лаборатор|рассыпн|rasip|упакованн|лёгкий|yengil|loyih|\bбор\b|\bbor\b|kerak|керак`)
	onlyNumber = regexp.MustCompile(`^[\d\s.,–-]+\s*\p{L}{0,6}\.?$`)
)

// Cargo – что за груз. ai – что понял ИИ: он ошибается ("чигит" → пиломатериалы),
// поэтому слово из текста важнее. Пусто – в тексте груз не назван.
func Cargo(text, ai string) string {
	plain := phones.ReplaceAllString(text, " ")
	if contLabel.MatchString(plain) {
		return "Пустой контейнер"
	}
	// "Груз: …" – самое надёжное место
	if m := cargoLabel.FindStringSubmatch(plain); m != nil {
		if k := known(m[1]); len(k) > 0 {
			return names(k)
		}
		v := strings.Trim(strings.TrimSpace(strings.FieldsFunc(m[1], func(r rune) bool { return r == '|' || r == ';' })[0]), " .,!-–—")
		if len([]rune(v)) >= 3 && len([]rune(v)) <= 40 && !notCargo.MatchString(v) && !onlyNumber.MatchString(v) {
			return capital(v)
		}
	}
	if k := known(plain); len(k) > 0 {
		return names(k)
	}
	ai = strings.TrimSpace(ai)
	if ai == "" || notCargo.MatchString(ai) || onlyNumber.MatchString(ai) || len([]rune(ai)) > 60 {
		return ""
	}
	return capital(ai)
}

// CargoUz – груз по-узбекски для узбекского экрана; незнакомое остаётся как есть.
func CargoUz(ru string) string {
	parts := strings.Split(ru, ", ")
	for i, p := range parts {
		for _, g := range goods {
			if strings.EqualFold(g.ru, p) {
				parts[i] = g.uz
				if i > 0 {
					parts[i] = strings.ToLower(g.uz)
				}
				break
			}
		}
	}
	if ru == "Пустой контейнер" {
		return "Bo‘sh konteyner"
	}
	return strings.Join(parts, ", ")
}

func names(k []int) string {
	var out []string
	for _, i := range k {
		n := goods[i].ru
		if len(out) > 0 {
			n = strings.ToLower(n)
		}
		dup := false
		for _, o := range out {
			dup = dup || strings.EqualFold(o, n)
		}
		if !dup {
			out = append(out, n)
		}
		if len(out) == 2 {
			break
		}
	}
	return strings.Join(out, ", ")
}

func capital(s string) string {
	r := []rune(s)
	if s == strings.ToUpper(s) {
		r = []rune(strings.ToLower(s))
	}
	r[0] = unicode.ToUpper(r[0])
	return string(r)
}
