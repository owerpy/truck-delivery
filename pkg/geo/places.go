package geo

import (
	"strings"
	"unicode"
)

// Районы и города Узбекистана по областям. Имена на узбекской латинице и по-русски,
// узбекскую кириллицу placeKey сводит к латинице сам. "!" – слово значит и что-то
// ещё ("kitob" – книга, "muborak" – поздравляю): верим ему только с падежом
// ("Kitobdan", "Kitobga") или перед словом "район", "область".
var placeNames = map[string]string{
	"Ташкент": `Toshkent Ташкент Chilonzor Чиланзар Sergeli Сергели Yunusobod Юнусабад Yakkasaroy Яккасарай Olmazor
		Uchtepa Mirobod Мирабад Shayxontohur Bektemir Бектемир Yashnobod Яшнабад Tashkent`,
	"Ташкентская область": `Angren Ангрен Olmaliq Алмалык Chirchiq Чирчик Bekobod Бекабад Ohangaron Ахангаран Bo'ka! Бука!
		Bo'stonliq Бостанлык G'azalkent Газалкент Chinoz Чиназ Qibray Кибрай Oqqo'rg'on Аккурган Parkent Паркент Piskent Пскент
		Quyichirchiq Куйичирчик O'rtachirchiq Уртачирчик Yuqorichirchiq Юкоричирчик To'ytepa Тойтепа Nurafshon Нурафшан Yangiyo'l Янгиюль Zangiota Зангиата Keles Келес`,
	"Андижан": `Andijon Андижан Asaka Асака Shahrixon Шахрихан Xonobod Ханабад Baliqchi Балыкчи Buloqboshi Булакбаши Izboskan Избаскан
		Jalaquduq Джалакудук Xo'jaobod Ходжаабад Qo'rg'ontepa Кургантепа Marhamat! Мархамат! Oltinko'l Алтынкуль Paxtaobod Пахтаабад Qorasuv Карасу Andijan`,
	"Бухара": `Buxoro Бухара Kogon Каган G'ijduvon Гиждуван Qorako'l! Каракуль! Qorovulbozor Караулбазар Jondor Жондор Peshku Пешку
		Romitan Ромитан Shofirkon Шафиркан Vobkent Вабкент Olot! Алат! Bukhara`,
	"Фергана": `Farg'ona Фергана Marg'ilon Маргилан Qo'qon Коканд Quvasoy Кувасай Quva! Кува! Beshariq Бешарык Bog'dod Багдад Buvayda Бувайда
		Dang'ara Дангара Furqat! Oltiariq Алтыарык Qo'shtepa Куштепа Rishton Риштан Toshloq! Ташлак! Uchko'prik Учкуприк Yozyovon Язъяван Vodil! Fergana`,
	"Джизак": `Jizzax Джизак Jizzakh Zomin Заамин G'allaorol Галляарал Do'stlik! Дустлик! Forish Фариш Paxtakor! Пахтакор! Zafarobod Зафарабад
		Zarbdor Зарбдар Arnasoy Арнасай Baxmal! Бахмал! Mirzacho'l`,
	"Кашкадарья": `Qashqadaryo Кашкадарья Qarshi Карши Shahrisabz Шахрисабз Шахрисябз Kitob! Китаб! G'uzor Гузар Koson! Касан! Muborak! Мубарек!
		Qamashi Камаши Chiroqchi Чиракчи Dehqonobod Дехканабад Kasbi! Касби! Mirishkor Миришкор Nishon! Нишан! Yakkabog' Яккабаг Ko'kdala Tallimarjon Талимарджан Beshkent Бешкент`,
	"Навои": `Navoiy Навои Zarafshon Зарафшан Uchquduq Учкудук Karmana Кармана Qiziltepa Кызылтепа Konimex Канимех Navbahor! Навбахор! Nurota Нурата
		Tomdi Тамды Xatirchi Хатырчи`,
	"Наманган": `Namangan Наманган Chust! Чуст! Pop! Пап! Chortoq Чартак Kosonsoy Касансай Mingbuloq Мингбулак Norin! To'raqo'rg'on Туракурган
		Uchqo'rg'on Учкурган Uychi Уйчи Yangiqo'rg'on Янгикурган Davlatobod`,
	"Самарканд": `Samarqand Самарканд Samarkand Kattaqo'rg'on Каттакурган Bulung'ur Булунгур Ishtixon Иштыхан Jomboy Джамбай Narpay Нарпай Nurobod! Нурабад!
		Oqdaryo Акдарья Paxtachi! Пахтачи! Payariq Пайарык Pastdarg'om Пастдаргом Qo'shrabot Кошрабад Toyloq Тайляк Urgut Ургут Juma! Ziyovuddin Зиадин`,
	"Сурхандарья": `Surxondaryo Сурхандарья Termiz Термез Denov Денау Sherobod Шерабад Boysun Байсун Jarqo'rg'on Джаркурган Qumqo'rg'on Кумкурган
		Sho'rchi Шурчи Sariosiyo Сариасия Oltinsoy Алтынсай Uzun! Узун! Muzrabot Музрабад Angor Ангор Qiziriq Кизирик Bandixon`,
	"Сырдарья": `Sirdaryo Сырдарья Guliston Гулистан Yangiyer Янгиер Shirin! Ширин! Boyovut Баяут Sardoba Сардоба Sayxunobod Сайхунабад Xovos Хаваст Mirzaobod Oqoltin!`,
	"Хорезм": `Xorazm Хорезм Urganch Ургенч Xiva Хива Xonqa Ханка Hazorasp Хазарасп Gurlan Гурлен Shovot Шават Bog'ot Багат Qo'shko'pir Кошкупыр
		Yangiariq Янгиарык Yangibozor! Pitnak Питнак Khorezm`,
	"Каракалпакстан": `Qoraqalpog'iston Каракалпакстан Nukus Нукус To'rtko'l Турткуль Beruniy Беруни Xo'jayli Ходжейли Qo'ng'irot Кунград Chimboy Чимбай
		Mo'ynoq Муйнак Taxiatosh Тахиаташ Taxtako'pir Тахтакупыр Ellikqal'a Элликкала Amudaryo Амударья Kegeyli Кегейли Shumanay Шуманай Mang'it Мангит`,
}

type placeInfo struct {
	region string
	vague  bool
	center bool // сама область или её главный город, а не район
	ru, uz string
}

// Как эти же места пишут в чатах: с ошибками, по-разговорному, без узбекских букв.
var placeSlips = map[string]string{
	"Ташкент": "Toshken Tashken", "Бухара": "Buxora G'ijdivon", "Наманган": "Nmangan", "Навои": "Navoyi Nurato",
	"Фергана": "Kokand Quqon Kokon", "Самарканд": "Samarqant Samarkant Samrqand Mirbozor", "Хорезм": "Xorazim",
	"Кашкадарья": "Shaxrisabs Shahrisabs Shahrisabiz Yakkaboq Qashqadarya Beshken", "Сурхандарья": "Surxandaryo Surxandarya Surxon Сурхондаре Saraosio Saraosiyo Sariosio Sariosiya Сариосия",
	"Каракалпакстан": "Qoraqalpoq Каракалпак Qoraqalpogiston",
}

// slipOf – опечатки в названиях районов, а не областей.
var slipOf = map[string]string{
	"Shaxrisabs": "Shahrisabz", "Shahrisabs": "Shahrisabz", "Shahrisabiz": "Shahrisabz", "Yakkaboq": "Yakkabog'", "Beshken": "Beshkent",
	"G'ijdivon": "G'ijduvon", "Kokand": "Qo'qon", "Quqon": "Qo'qon", "Kokon": "Qo'qon", "Nurato": "Nurota",
	"Saraosio": "Sariosiyo", "Saraosiyo": "Sariosiyo", "Sariosio": "Sariosiyo", "Sariosiya": "Sariosiyo", "Сариосия": "Sariosiyo",
}

var places = func() map[string]placeInfo {
	m := map[string]placeInfo{}
	for region, names := range placeNames {
		list := strings.Fields(names)
		for i, n := range list {
			p := placeInfo{region: region, vague: strings.HasSuffix(n, "!"), center: i < 2}
			// имена идут парами: "Nurota Нурата"; без пары показываем как есть
			p.ru = strings.TrimSuffix(n, "!")
			p.uz = p.ru
			if isLatin(n) && i+1 < len(list) && !isLatin(list[i+1]) {
				p.ru = strings.TrimSuffix(list[i+1], "!")
			} else if !isLatin(n) && i > 0 {
				p.uz = strings.TrimSuffix(list[i-1], "!")
			}
			p.uz = strings.NewReplacer("o'", "o‘", "g'", "g‘", "O'", "O‘", "G'", "G‘", "'", "’").Replace(p.uz)
			m[squeeze(placeKey(strings.TrimSuffix(n, "!")))] = p
		}
	}
	for region, names := range placeSlips {
		for _, n := range strings.Fields(names) {
			p := placeInfo{region: region, center: true}
			if d := slipOf[n]; d != "" {
				p = m[squeeze(placeKey(d))]
			}
			m[squeeze(placeKey(n))] = p
		}
	}
	for _, n := range strings.Fields("Tashkent Andijan Bukhara Fergana Jizzakh Samarkand Khorezm") {
		k := squeeze(placeKey(n))
		p := m[k]
		p.center = true
		m[k] = p
	}
	// "Jarqo'rg'on" пишут и "Jarqurgon", и "Жарқурғон", и "Jarkurgan"
	variants := map[string]placeInfo{}
	for k, p := range m {
		if strings.Contains(k, "korgon") {
			for _, v := range []string{"kurgon", "korgan", "kurgan"} {
				variants[strings.Replace(k, "korgon", v, 1)] = p
			}
		}
	}
	for k, p := range variants {
		if _, busy := m[k]; !busy {
			m[k] = p
		}
	}
	return m
}()

var cyr = map[rune]string{
	'а': "a", 'б': "b", 'в': "v", 'г': "g", 'ғ': "g", 'д': "d", 'е': "e", 'ё': "yo", 'ж': "j", 'з': "z", 'и': "i", 'й': "y", 'к': "k", 'қ': "k",
	'л': "l", 'м': "m", 'н': "n", 'о': "o", 'ў': "o", 'п': "p", 'р': "r", 'с': "s", 'т': "t", 'у': "u", 'ф': "f", 'х': "h", 'ҳ': "h", 'ц': "s",
	'ч': "ch", 'ш': "sh", 'щ': "sh", 'ы': "i", 'э': "e", 'ю': "yu", 'я': "ya", 'ъ': "", 'ь': "", 'x': "h", 'q': "k",
	// турецкая раскладка: "Toşkent", "Farğona"
	'ş': "sh", 'ğ': "g", 'ı': "i", 'ö': "o", 'ü': "u", 'ç': "ch",
}

func isLatin(s string) bool { return s[0] < 0x80 }

const apostrophes = "'‘’ʻʼ`´"

// placeKey сводит написания к одному: "Тўрақўрғон", "To‘raqo‘rg‘on" и "Toraqorgon" → "torakorgon".
// Key – слово латиницей без узбекских букв: для сравнения слов из объявлений.
func Key(s string) string { return squeeze(placeKey(s)) }

func placeKey(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if c, ok := cyr[r]; ok {
			b.WriteString(c)
		} else if r >= 'a' && r <= 'z' {
			b.WriteRune(r)
		}
	}
	return strings.ReplaceAll(b.String(), "ye", "e")
}

// squeeze убирает двойные буквы: "Каттақўрғон" и "Kataqorgon" – одно и то же.
func squeeze(s string) string {
	out := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		if i == 0 || s[i] != s[i-1] {
			out = append(out, s[i])
		}
	}
	return string(out)
}

type role int

const (
	roleNone role = iota
	roleFrom
	roleTo
)

type mention struct {
	region string
	role   role
	center bool
}

var suffixes = []struct {
	s string
	r role
}{
	{"gacha", roleTo}, {"dagi", roleNone}, {"dan", roleFrom}, {"tan", roleFrom}, {"ga", roleTo}, {"ka", roleTo}, {"da", roleNone}, {"an", roleFrom},
}

// find – место в одном слове: само слово или с падежом.
func find(word string) (placeInfo, role, bool) {
	if p, ok := places[squeeze(word)]; ok {
		return p, roleNone, true
	}
	for _, x := range suffixes {
		if base, ok := strings.CutSuffix(word, x.s); ok && len(base) >= 3 {
			if p, ok := places[squeeze(base)]; ok {
				return p, x.r, true
			}
			// притяжательное: "Surxondaryo Oltinsoyidan"
			if short, ok := strings.CutSuffix(base, "i"); ok && len(short) >= 5 {
				if p, ok := places[squeeze(short)]; ok {
					return p, x.r, true
				}
			}
		}
	}
	// по-русски: "из Ташкента", "в Бухару", "до Навои"
	for _, end := range []string{"a", "u", "e", "i"} {
		base, ok := strings.CutSuffix(word, end)
		if !ok || len(base) < 4 {
			continue
		}
		for _, nom := range []string{"", "a", "ya"} {
			if p, ok := places[squeeze(base+nom)]; ok {
				return p, roleNone, true
			}
		}
	}
	return placeInfo{}, roleNone, false
}

// district – слово "район, область, город" после названия и его падеж.
func district(word string) (role, bool) {
	if _, _, place := find(word); place {
		return roleNone, false // "Shahrisabz" – не "shahri"
	}
	for _, w := range []string{"viloyat", "tuman", "shahr", "shahar", "rayon", "oblast"} {
		if strings.HasPrefix(word, w) {
			switch {
			case strings.HasSuffix(word, "dan"):
				return roleFrom, true
			case strings.HasSuffix(word, "ga"):
				return roleTo, true
			}
			return roleNone, true
		}
	}
	return roleNone, false
}

type token struct {
	key string
	sep string // что стоит перед словом
}

func tokens(text string) []token {
	var out []token
	var word, sep strings.Builder
	flush := func() {
		if k := placeKey(word.String()); k != "" {
			out = append(out, token{k, sep.String()})
			sep.Reset()
		}
		word.Reset()
	}
	for _, r := range text {
		if unicode.IsLetter(r) || word.Len() > 0 && strings.ContainsRune(apostrophes, r) {
			word.WriteRune(r)
			continue
		}
		if word.Len() > 0 {
			flush()
		}
		sep.WriteRune(r)
	}
	flush()
	return joinSplit(out)
}

// joinSplit склеивает название, которое написали в два слова: "Yangi yoldan" →
// "Yangiyo‘l", "Yuqori Chirchiq" → "Yuqorichirchiq", "Jala quduq" → "Jalaquduq".
func joinSplit(ts []token) []token {
	out := ts[:0:0]
	for i := 0; i < len(ts); i++ {
		if i+1 < len(ts) && ts[i+1].sep == " " && len(ts[i].key) >= 4 && len(ts[i+1].key) >= 3 {
			if _, _, alone := find(ts[i].key); !alone {
				if p, _, ok := find(ts[i].key + ts[i+1].key); ok && !p.vague {
					out = append(out, token{ts[i].key + ts[i+1].key, ts[i].sep})
					i++
					continue
				}
			}
		}
		out = append(out, ts[i])
	}
	return out
}

// Чем в объявлениях соединяют "откуда" и "куда".
const arrows = "→➡⇒⟶➔➜➝»>-–—−~=/_"

// mentions – места в тексте и их роль: по падежу, предлогу или паре "Buxoro → Shahrisabz".
func mentions(text string) []mention {
	ts := tokens(text)
	type hit struct {
		mention
		vague  bool
		arrow  bool // перед местом стрелка или тире после другого места
		joined bool // между ним и прошлым местом нет других слов
		line   bool // стоит на новой строке
	}
	var hits []hit
	prev := -2 // номер последнего слова прошлого места
	for i := 0; i < len(ts); i++ {
		p, r, ok := find(ts[i].key)
		if !ok {
			continue
		}
		end, named := i, false
		if i+1 < len(ts) && !strings.ContainsAny(ts[i+1].sep, "\n,") {
			if dr, is := district(ts[i+1].key); is {
				end, named = i+1, true
				if r == roleNone {
					r = dr
				}
			}
		}
		// падеж отдельным словом: "Navoiy dan", "Buxoro ga"
		if r == roleNone && end+1 < len(ts) && strings.TrimSpace(ts[end+1].sep) == "" && !strings.Contains(ts[end+1].sep, "\n") {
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
		h := hit{mention: mention{p.region, r, p.center}, vague: p.vague && r == roleNone && !named}
		if prev == i-1 && !strings.ContainsAny(ts[i].sep, ",;.:0123456789") {
			h.joined = true
			h.arrow = strings.ContainsAny(ts[i].sep, arrows)
			h.line = strings.Contains(ts[i].sep, "\n")
		}
		hits = append(hits, h)
		prev, i = end, end
	}
	// слово с двумя значениями считаем местом, только если оно в паре со стрелкой
	for i := range hits {
		if hits[i].vague && (hits[i].arrow || i+1 < len(hits) && hits[i+1].arrow) {
			hits[i].vague = false
		}
	}
	var out []mention
	for i := 0; i < len(hits); {
		// цепочка мест подряд: первое – откуда, последнее – куда
		j := i + 1
		for j < len(hits) && hits[j].joined && !hits[j].vague && !hits[j-1].vague && !(hits[j].line && j-i >= 2) {
			j++
		}
		plain := j-i >= 2
		for _, h := range hits[i:j] {
			plain = plain && h.role == roleNone
		}
		if plain {
			hits[i].role, hits[j-1].role = roleFrom, roleTo
		}
		for _, h := range hits[i:j] {
			if !h.vague {
				out = append(out, h.mention)
			}
		}
		i = j
	}
	return out
}

// PlaceRegion – область для слова из объявления: "To‘raqo‘rg‘on" → "Наманган".
// Название области возвращает как есть, незнакомое место – "".
func PlaceRegion(s string) string {
	if c := Canonical(strings.TrimSpace(s)); KnownRegion(c) {
		return c
	}
	for _, w := range strings.FieldsFunc(s, func(r rune) bool { return !unicode.IsLetter(r) && !strings.ContainsRune(apostrophes, r) }) {
		if p, _, ok := find(placeKey(w)); ok {
			return p.region
		}
	}
	return ""
}

// FixRoute сверяет маршрут, который разобрал ИИ, с текстом объявления.
// Незнакомое место приводит к области, а область, которой в тексте нет вовсе,
// заменяет на ту, что в тексте стоит на этом месте: "Buxorodan Shahrisabzga", "Buxoro → Shahrisabz".
// Сомневаемся – не трогаем; зарубежные направления не трогаем никогда.
func FixRoute(from, to, text string) (string, string) {
	if r := PlaceRegion(from); r != "" {
		from = r
	}
	if r := PlaceRegion(to); r != "" {
		to = r
	}
	ms := mentions(text)
	newFrom, newTo := pick(from, ms, roleFrom), pick(to, ms, roleTo)
	// Оба конца вышли одинаковыми, а в тексте один из них явно другой: "Самарканд (Нарпай) – Кукон".
	if sameArea(newFrom, newTo) {
		if r := another(newTo, ms, roleTo); r != "" {
			newTo = r
		} else if r := another(newFrom, ms, roleFrom); r != "" {
			newFrom = r
		}
	}
	// Роль по тексту не видна, но область ИИ выдумал, а в тексте осталась ровно одна другая.
	if newTo == to {
		newTo = onlyLeft(to, newFrom, ms, text, roleTo)
	}
	if newFrom == from {
		newFrom = onlyLeft(from, newTo, ms, text, roleFrom)
	}
	// Второй конец ИИ не назвал: одна и та же область на обоих – это груз внутри неё
	// или просто подпись "#БУХАРА #BUXORO".
	if to == "" && (newTo == "" || newTo == newFrom) {
		newTo = sameRegion(newFrom, ms)
	} else if from == "" && newFrom == newTo {
		newFrom = ""
	}
	return foreignName(newFrom, text), foreignName(newTo, text)
}

// sameRegion – груз внутри области: "Navoiy dan Nurotaga". Второе место – район,
// поэтому подпись "#NAVOIY" в конце объявления сюда не попадёт.
func sameRegion(from string, ms []mention) string {
	seen := false
	for _, m := range ms {
		if !uzRegions[from] || m.region != from {
			return ""
		}
		if seen && !m.center && m.role != roleFrom {
			return from
		}
		seen = seen || m.role == roleFrom
	}
	return ""
}

// another – первое место с нужной ролью, если среди мест с этой ролью нет области cur.
func another(cur string, ms []mention, want role) string {
	first := ""
	for _, m := range ms {
		if m.role != want {
			continue
		}
		if sameArea(m.region, cur) {
			return ""
		}
		if first == "" {
			first = m.region
		}
	}
	return first
}

// onlyLeft заменяет область, которой в тексте нет, на единственную, что осталась
// кроме другого конца: "Yo'nalish: Toshkent, Yo'nalish: Qarshi".
func onlyLeft(cur, other string, ms []mention, text string, want role) string {
	if other == "" || cur != "" && !uzRegions[cur] {
		return cur
	}
	left, otherSeen := "", false
	for _, m := range ms {
		switch {
		case cur != "" && sameArea(m.region, cur):
			return cur
		case sameArea(m.region, other):
			otherSeen = true
		case left != "" && left != m.region:
			return cur
		default:
			left = m.region
		}
	}
	// На этом месте в тексте стоит село, которого мы не знаем: его ИИ мог понять верно.
	if left == "" || !otherSeen && !Abroad(other) || unknownAt(text, want) {
		return cur
	}
	return left
}

// unknownAt – рядом с известным местом стоит незнакомое слово на месте "откуда" или "куда":
// "Buxoro → Qumrabot", "Toshkentdan Qumrabotga".
func unknownAt(text string, want role) bool {
	ts := tokens(text)
	known := func(i int) bool { _, _, ok := find(ts[i].key); return ok }
	for i := 1; i < len(ts); i++ {
		if strings.Contains(ts[i].sep, "\n") {
			continue
		}
		arrow := strings.ContainsAny(ts[i].sep, arrows)
		a, b := known(i-1), known(i)
		if want == roleTo && a && !b {
			if _, is := district(ts[i].key); !is && (arrow || len(ts[i].key) > 5 && strings.HasSuffix(ts[i].key, "ga")) {
				return true
			}
		}
		if want == roleFrom && !a && b && (arrow || len(ts[i-1].key) > 6 && strings.HasSuffix(ts[i-1].key, "dan")) {
			return true
		}
	}
	return false
}

// foreignName – зарубежный город, который ИИ записал латиницей, берём из текста как есть:
// "Klaipeda" → "Клайпеда".
func foreignName(cur, text string) string {
	loose := func(s string) string {
		return squeeze(strings.NewReplacer("ts", "s", "y", "i").Replace(placeKey(s)))
	}
	switch loose(cur) {
	case "turkei", "turkiia":
		return "Турция"
	}
	latin := func(r rune) bool { return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' }
	if len(cur) < 4 || strings.IndexFunc(cur, func(r rune) bool { return !latin(r) }) >= 0 {
		return cur
	}
	for _, w := range strings.FieldsFunc(text, func(r rune) bool { return !unicode.IsLetter(r) }) {
		if strings.IndexFunc(w, latin) < 0 && loose(w) == loose(cur) {
			rs := []rune(strings.ToLower(w))
			return string(unicode.ToUpper(rs[0])) + string(rs[1:])
		}
	}
	return cur
}

func pick(cur string, ms []mention, want role) string {
	if cur != "" && (Abroad(cur) || isFar(cur)) {
		return cur
	}
	found, seen, seenOnlyOpposite := "", false, true
	for _, m := range ms {
		if sameArea(m.region, cur) {
			seen = true
			if m.role == want || m.role == roleNone {
				seenOnlyOpposite = false
			}
		}
		if m.role != want {
			continue
		}
		if found != "" && found != m.region {
			// несколько направлений: не угадываем
			return cur
		}
		found = m.region
	}
	// область в тексте есть, и не только на другом конце маршрута, – ИИ не выдумал
	if found == "" || seen && !seenOnlyOpposite {
		return cur
	}
	return found
}

// sameArea – Ташкент и Ташкентскую область в объявлениях не различают.
func sameArea(a, b string) bool {
	t := func(s string) string {
		if s == "Ташкентская область" {
			return "Ташкент"
		}
		return s
	}
	return t(a) == t(b)
}
