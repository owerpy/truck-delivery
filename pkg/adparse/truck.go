package adparse

import (
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/truck-delivery/platform/pkg/geo"
)

// Объявление водителя "есть машина, нужен груз": его читает заказчик.

var (
	logist   = regexp.MustCompile(`(?i)men\s+logist|мен\s+логист|я\s+логист|mashina\s+topib\s+ber|машина\s+топиб\s+бер`)
	anywhere = regexp.MustCompile(`(?i)istalgan|исталган|har\s+qanday\s+(?:tomon|joy|yo)|ҳар\s+қандай\s+(?:томон|жой|йў)|хар\s+кандай\s+(?:томон|жой|йу)|farqi\s+yo|фарқи\s+йў|фарки\s+йу|в\s+любо[йем]|куда\s+угодно|любое\s+направление|butun\s+o.?zbekiston|по\s+всему\s+узбекистану|вил(?:оят|аят)ларга|viloyatlarga`)
	loads    = regexp.MustCompile(`(?i)(?:^|[^\d.,+])(\d{1,2}(?:[.,]\d)?)\s*(?:(?:tonn|тонн|tona|тона)\p{L}*|(?:tn|тн|t|т)(?:l[iy]\p{L}*|л[иы]\p{L}*)?)(?:[^\p{L}]|$)`)
	kilos    = regexp.MustCompile(`(?i)(?:^|\D)(\d{3,4})\s*(?:kg|кг)`)
)

// IsLogist – пишет посредник, а не водитель.
func IsLogist(text string) bool { return logist.MatchString(text) }

// Anywhere – водитель едет в любую сторону.
func Anywhere(text string) bool { return anywhere.MatchString(text) }

// Capacity – сколько берёт машина, в килограммах. 0 – не написано.
func Capacity(text string) float64 {
	text = phones.ReplaceAllString(text, " ")
	best := 0.0
	for _, m := range loads.FindAllStringSubmatch(text, -1) {
		if v, err := strconv.ParseFloat(strings.Replace(m[1], ",", ".", 1), 64); err == nil && v >= 0.3 && v <= 45 {
			best = max(best, v*1000)
		}
	}
	if best > 0 {
		return best
	}
	if m := kilos.FindStringSubmatch(text); m != nil {
		v, _ := strconv.ParseFloat(m[1], 64)
		return v
	}
	return 0
}

// Goals – куда едет машина: "Samarqand Toshkentgacha" – это два места.
func Goals(from, text string) []geo.Spot {
	var out []geo.Spot
	for _, s := range geo.Spots(text) {
		if s.From || s.Region == from {
			continue
		}
		seen := false
		for _, x := range out {
			seen = seen || x.Region == s.Region
		}
		if !seen {
			out = append(out, s)
		}
	}
	return out
}

var days = []struct {
	re  *regexp.Regexp
	add int // через сколько дней; от 10 – день недели, 10 – воскресенье
}{
	{word(`индинга|indinga|послезавтра`), 2},
	{word(`ertaga|эртага|ертага|завтра`), 1},
	{word(`bugun\p{L}*|бугун\p{L}*|сегодня|hozir\p{L}*|ҳозир\p{L}*|хозир\p{L}*|сейчас|tayyor|тайёр`), 0},
	{word(`yakshanba\p{L}*|якшанба\p{L}*|в воскресенье`), 10},
	{word(`dushanba\p{L}*|душанба\p{L}*|в понедельник`), 11},
	{word(`seshanba\p{L}*|seyshanba\p{L}*|сешанба\p{L}*|сейшанба\p{L}*|во вторник`), 12},
	{word(`chorshanba\p{L}*|чоршанба\p{L}*|в среду`), 13},
	{word(`payshanba\p{L}*|пайшанба\p{L}*|в четверг`), 14},
	{word(`juma|jumaga|жума|жумага|в пятницу`), 15},
	{word(`shanba|shanbaga|шанба|шанбага|в субботу`), 16},
}

func word(s string) *regexp.Regexp {
	return regexp.MustCompile(`(?i)(?:^|[^\p{L}])(?:` + s + `)(?:[^\p{L}]|$)`)
}

// FreeOn – день, с которого машина свободна. posted – когда написали, в местном времени.
func FreeOn(text string, posted time.Time) (time.Time, bool) {
	day := time.Date(posted.Year(), posted.Month(), posted.Day(), 0, 0, 0, 0, posted.Location())
	for _, d := range days {
		if !d.re.MatchString(text) {
			continue
		}
		add := d.add
		if add >= 10 {
			add = (add - 10 - int(day.Weekday()) + 7) % 7
		}
		return day.AddDate(0, 0, add), true
	}
	return time.Time{}, false
}
