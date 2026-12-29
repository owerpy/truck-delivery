package geo

import "strings"

// Зарубежные страны и города, куда возят грузы: код, название на экране, как ещё
// пишут страну и города. Нужны, когда ИИ понял страну, а само место оставил пустым:
// "САМАРКАНД - БЕЛАРУСЬ МИНСК", "САМАРҚАНД → ГРУЗИЯ".
var abroad = []struct{ code, name, also, cities string }{
	{"BY", "Беларусь", "Belarus Белоруссия Беларуссия Беларусия", "Минск Брест Гомель Витебск Могилев Гродно Новополоцк Полоцк Бобруйск Барановичи Борисов Пинск Орша Солигорск"},
	{"GE", "Грузия", "Gruziya Georgia", "Тбилиси Батуми Кутаиси Рустави"},
	{"AZ", "Азербайджан", "Ozarbayjon Azerbaijan", "Баку Гянджа Сумгаит"},
	{"AM", "Армения", "Armaniston Armenia", "Ереван Гюмри"},
	{"RU", "Россия", "Rossiya Russia", `Москва Питер Новосибирск Екатеринбург Казань Самара Оренбург Челябинск Тюмень Тобольск Омск Томск Уфа Пермь
		Краснодар Воронеж Волгоград Саратов Тула Иваново Кемерово Барнаул Красноярск Иркутск Нижнекамск Тольятти Пенза Ульяновск
		Астрахань Ставрополь Рязань Тверь Ярославль Смоленск Брянск Курск Белгород Липецк Калуга Ижевск Киров Сургут Магнитогорск Новокузнецк Хабаровск Владивосток Махачкала Тавда Тамбов Чехов Коломна Подольск Набережные Елабуга Нижневартовск Курган Орск Сызрань Шахтёрск Сыктывкар`},
	{"KZ", "Казахстан", "Qozog'iston Kazakhstan", `Алматы Астана Шымкент Чимкент Караганда Актобе Тараз Кызылорда Павлодар Костанай Атырау Актау Уральск Кокшетау Петропавловск Экибастуз Туркестан Сарыагаш Нур-Жолы`},
	{"KG", "Кыргызстан", "Qirg'iziston Киргизия Kyrgyzstan", "Бишкек"},
	{"TJ", "Таджикистан", "Tojikiston Tajikistan", "Душанбе Худжанд Куляб Бохтар"},
	{"TM", "Туркменистан", "Turkmaniston Туркмания Turkmenistan", "Ашхабад Туркменабад Мары Дашогуз"},
	{"TR", "Турция", "Turkiya Turkey", "Стамбул Мерсин Анкара Измир Конья"},
	{"CN", "Китай", "Xitoy China", "Кашгар Урумчи Хоргос Гуанчжоу Улугчат Иркештам"},
	{"IR", "Иран", "Eron Iran", "Тегеран Мешхед Серахс"},
	{"AF", "Афганистан", "Afg'oniston Afghanistan", "Кабул Хайратон Герат Тургунди"},
	{"MN", "Монголия", "Mongoliya Mongolia", "Улан-Батор"},
	{"LT", "Литва", "Litva Lithuania", "Клайпеда Вильнюс Каунас"},
	{"LV", "Латвия", "Latviya Latvia", "Рига"},
	{"PL", "Польша", "Polsha Poland", "Варшава"},
	{"DE", "Германия", "Germaniya Germany", "Берлин Гамбург"},
	{"UA", "Украина", "Ukraina Ukraine", "Киев Одесса"},
}

type farPlace struct {
	name, code string
	city       bool
}

// farRegion – области, которые есть в приложении: по ним считаются расстояние и цена.
var farRegion = map[string]string{
	"Новосибирск": "Новосибирская обл.", "Екатеринбург": "Свердловская обл.", "Челябинск": "Челябинская обл.", "Магнитогорск": "Челябинская обл.",
	"Оренбург": "Оренбургская обл.", "Орск": "Оренбургская обл.", "Самара": "Самарская обл.", "Тольятти": "Самарская обл.", "Сызрань": "Самарская обл.",
	"Краснодар": "Краснодарский край", "Тюмень": "Тюменская обл.", "Тобольск": "Тюменская обл.", "Тавда": "Свердловская обл.",
	"Казань": "Татарстан", "Нижнекамск": "Татарстан", "Елабуга": "Татарстан", "Уфа": "Башкортостан", "Питер": "Санкт-Петербург", "Чимкент": "Шымкент",
	"Чехов": "Москва", "Коломна": "Москва", "Подольск": "Москва", "Худжанд": "Согдийская обл.", "Мары": "Марыйский велаят", "Дашогуз": "Дашогузский велаят",
	"Туркменабад": "Лебапский велаят",
}

func (p farPlace) region() string {
	if r := farRegion[p.name]; r != "" {
		return r
	}
	return p.name
}

var farPlaces = func() map[string]farPlace {
	m := map[string]farPlace{}
	for _, c := range abroad {
		for _, n := range strings.Fields(c.name + " " + c.also) {
			m[squeeze(placeKey(n))] = farPlace{c.name, c.code, false}
		}
		for _, n := range strings.Fields(c.cities) {
			m[squeeze(placeKey(n))] = farPlace{n, c.code, true}
		}
	}
	// как пишут в чатах
	for slip, n := range map[string]string{
		"Maskva": "Москва", "Moskov": "Москва", "Иванова": "Иваново",
		"Tombov": "Тамбов", "Shymkent": "Шымкент", "Shimkint": "Шымкент", "Chimkint": "Шымкент", "Улан": "Улан-Батор", "Novosibirski": "Новосибирск",
		"Ostona": "Астана", "Петербург": "Питер", "Olmaota": "Алматы",
		"Могилёв": "Могилев", "Шахтерск": "Шахтёрск", "Сыктивкар": "Сыктывкар", "Коня": "Конья", "Saraxs": "Серахс", "Нуржолы": "Нур-Жолы",
	} {
		m[squeeze(placeKey(slip))] = m[squeeze(placeKey(n))]
	}
	for _, n := range []string{"Sverlodsk", "Sverdlovsk", "Свердловск"} { // область, а не Екатеринбург
		m[squeeze(placeKey(n))] = farPlace{"Свердловская обл.", "RU", true}
	}
	return m
}()

// farCode – код страны, как бы её ни записал ИИ: "BY", "Беларусь", "Belarus".
func farCode(s string) string {
	s = strings.TrimSpace(s)
	for _, c := range abroad {
		if strings.EqualFold(s, c.code) {
			return c.code
		}
	}
	if p, ok := farPlaces[squeeze(placeKey(s))]; ok && !p.city {
		return p.code
	}
	return ""
}

// isFar – зарубежное место из справочника целиком: "Тобольск".
func isFar(s string) bool {
	_, ok := farPlaces[squeeze(placeKey(s))]
	return ok
}

// far – зарубежное место в одном слове, можно с падежом: "Москвага", "из Минска".
func far(word string) (farPlace, bool) {
	if p, ok := farPlaces[squeeze(word)]; ok {
		return p, true
	}
	for _, x := range suffixes {
		if base, ok := strings.CutSuffix(word, x.s); ok && len(base) >= 4 {
			if p, ok := farPlaces[squeeze(base)]; ok {
				return p, true
			}
		}
	}
	for _, end := range []string{"a", "u", "e", "i"} {
		base, ok := strings.CutSuffix(word, end)
		if !ok || len(base) < 4 {
			continue
		}
		for _, nom := range []string{"", "a", "ya"} {
			if p, ok := farPlaces[squeeze(base+nom)]; ok {
				return p, true
			}
		}
	}
	return farPlace{}, false
}

// FarName приводит зарубежное место, как его записал ИИ, к виду на экране: "НИЖНЕКАМСК" →
// "Татарстан", "Иванова" → "Иваново". Названа только страна, а город в тексте есть – берём город.
func FarName(cur, text string) string {
	p, ok := farPlaces[squeeze(placeKey(cur))]
	if !ok {
		if v, is := far(placeKey(cur)); !is || strings.ContainsAny(strings.TrimSpace(cur), " .-") {
			return cur
		} else {
			p = v
		}
	}
	if !p.city {
		for _, t := range tokens(text) {
			if c, is := far(t.key); is && c.city && c.code == p.code {
				return c.region()
			}
		}
	}
	return p.region()
}

// FillAbroad дописывает пустой конец маршрута, если груз идёт за границу или оттуда:
// город из текста, а нет города – страна. Заполненный конец не трогает, кроме случая,
// когда ИИ поставил одну область на оба конца, а в тексте "Тобольск - Хоразм".
func FillAbroad(from, to, fromCountry, toCountry, text string) (string, string, string, string) {
	if from != "" && from == to && uzRegions[from] {
		if p, first, ok := farPair(text); ok {
			if first {
				return p.region(), to, p.code, toCountry
			}
			return from, p.region(), fromCountry, p.code
		}
	}
	if from == "" && to != "" {
		from, fromCountry = fill(fromCountry, text)
	} else if to == "" && from != "" {
		to, toCountry = fill(toCountry, text)
	}
	return from, to, fromCountry, toCountry
}

func fill(country, text string) (string, string) {
	if country == "UZ" {
		return "", country
	}
	code := farCode(country)
	if country != "" && code == "" {
		// Страны нет в справочнике: её название лучше прочерка, а код "FR" человеку не скажет ничего.
		if len(country) <= 3 {
			return "", country
		}
		return country, country
	}
	var state, city farPlace
	codes := map[string]bool{}
	for _, t := range tokens(text) {
		p, ok := far(t.key)
		if !ok || code != "" && p.code != code {
			continue
		}
		codes[p.code] = true
		if p.city && city.name == "" {
			city = p
		} else if !p.city && state.name == "" {
			state = p
		}
	}
	// Страну ИИ не назвал: верим тексту, только если она там одна.
	if code == "" && len(codes) != 1 {
		return "", country
	}
	best := city
	if best.name == "" {
		best = state
	}
	if best.name == "" {
		for _, c := range abroad {
			if c.code == code {
				return c.name, country
			}
		}
	}
	if country == "" {
		country = best.code
	}
	return best.region(), country
}

// farPair – зарубежный город в паре с нашим местом через стрелку или тире.
// first – он стоит первым, то есть это "откуда".
func farPair(text string) (p farPlace, first, ok bool) {
	ts := tokens(text)
	for i := 1; i < len(ts); i++ {
		if strings.Contains(ts[i].sep, "\n") || !strings.ContainsAny(ts[i].sep, arrows) {
			continue
		}
		a, aFar := far(ts[i-1].key)
		b, bFar := far(ts[i].key)
		_, _, aOur := find(ts[i-1].key)
		_, _, bOur := find(ts[i].key)
		switch {
		case aFar && bOur && !bFar:
			return a, true, true
		case bFar && aOur && !aFar:
			return b, false, true
		}
	}
	return farPlace{}, false, false
}
