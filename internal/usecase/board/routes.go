package board

import (
	"context"
	"sort"
	"strings"
	"time"

	"github.com/truck-delivery/platform/internal/domain/entity"
)

// Подбор выгодного маршрута.
//
// Водителю, который едет из А в Б, не обязательно брать один прямой груз.
// Часто выгоднее собрать цепочку: А→П за 700 и П→Б за 900 дают 1600 вместо
// прямых 1000. Здесь мы перебираем такие цепочки по объявлениям с доски
// и считаем, сколько каждая принесёт и какой ценой в километрах.

// RouteLeg — одно плечо маршрута.
type RouteLeg struct {
	Ad       *entity.BoardAd
	Price    Price
	PriceUSD float64
	Km       float64
}

// RouteOption — вариант проезда из А в Б: одно или несколько плеч.
type RouteOption struct {
	Legs      []RouteLeg
	TotalUSD  float64 // сумма известных цен, приблизительно в долларах
	AllPriced bool    // у всех ли плеч распознана цена
	TotalKm   float64
	DetourKm  float64 // насколько длиннее прямого пути
	GainUSD   float64 // выигрыш против лучшего прямого груза
}

// RouteResult — что показываем водителю.
type RouteResult struct {
	From       string
	To         string
	DirectKm   float64
	BestDirect *RouteOption
	Options    []*RouteOption
	Scanned    int // сколько объявлений участвовало в подборе
}

// RouteParams — настройки подбора.
type RouteParams struct {
	From        string
	To          string
	MaxLegs     int     // 2 или 3
	MaxDetourKm float64 // допустимый крюк против прямой дороги
	VehicleType string  // если у водителя конкретный кузов
	Limit       int     // сколько вариантов вернуть
	FreshHours  int     // насколько старые объявления ещё считать актуальными
}

func (p *RouteParams) normalize() {
	if p.MaxLegs < 2 || p.MaxLegs > 3 {
		p.MaxLegs = 3
	}
	if p.MaxDetourKm <= 0 || p.MaxDetourKm > 3000 {
		p.MaxDetourKm = 400
	}
	if p.Limit <= 0 || p.Limit > 50 {
		p.Limit = 15
	}
	// груз живёт недолго: трёхдневное объявление водителю уже бесполезно
	if p.FreshHours <= 0 || p.FreshHours > 24*14 {
		p.FreshHours = 72
	}
}

// перебирать все объявления подряд незачем: в каждом направлении берём
// самые дорогие — именно они делают цепочку выгодной
const perDirectionCap = 20

// FindRoutes подбирает варианты проезда из А в Б по объявлениям доски.
func (uc *useCase) FindRoutes(ctx context.Context, p RouteParams) (*RouteResult, error) {
	p.normalize()
	from, to := strings.TrimSpace(p.From), strings.TrimSpace(p.To)

	// берём не последние объявления подряд, а весь коридор: области, заезд
	// в которые укладывается в допустимый крюк
	since := time.Now().Add(-time.Duration(p.FreshHours) * time.Hour)
	ads, err := uc.repo.ListAdsInCorridor(
		ctx, corridorRegions(from, to, p.MaxDetourKm), p.VehicleType, since, 0)
	if err != nil {
		return nil, err
	}

	// индекс «откуда» → объявления, уже с разобранной ценой
	byFrom := map[string][]RouteLeg{}
	for _, a := range ads {
		if a.FromRegion == "" || a.ToRegion == "" || a.FromRegion == a.ToRegion {
			continue
		}
		pr := ParsePrice(a.PriceText)
		byFrom[a.FromRegion] = append(byFrom[a.FromRegion], RouteLeg{
			Ad:       a,
			Price:    pr,
			PriceUSD: pr.USD(),
			Km:       distanceKm(a.FromRegion, a.ToRegion),
		})
	}
	for k := range byFrom {
		list := byFrom[k]
		sort.SliceStable(list, func(i, j int) bool { return list[i].PriceUSD > list[j].PriceUSD })
		if len(list) > perDirectionCap {
			list = list[:perDirectionCap]
		}
		byFrom[k] = list
	}

	res := &RouteResult{From: from, To: to, DirectKm: distanceKm(from, to), Scanned: len(ads)}

	// прямые грузы
	for _, leg := range byFrom[from] {
		if leg.Ad.ToRegion != to {
			continue
		}
		opt := buildOption([]RouteLeg{leg}, res.DirectKm)
		if res.BestDirect == nil || opt.TotalUSD > res.BestDirect.TotalUSD {
			res.BestDirect = opt
		}
		res.Options = append(res.Options, opt)
	}

	// цепочки: два и три плеча
	var walk func(path []RouteLeg, at string, visited map[string]bool)
	walk = func(path []RouteLeg, at string, visited map[string]bool) {
		if len(path) >= p.MaxLegs {
			return
		}
		for _, leg := range byFrom[at] {
			next := leg.Ad.ToRegion
			step := append(append([]RouteLeg{}, path...), leg)
			// проверку «уже были» делаем после цели: конечный регион
			// помечен посещённым, иначе цепочки до него не нашлись бы
			if next != to && visited[next] {
				continue
			}
			if next == to {
				if len(step) >= 2 {
					if opt := buildOption(step, res.DirectKm); opt != nil &&
						(res.DirectKm == 0 || opt.DetourKm <= p.MaxDetourKm) {
						res.Options = append(res.Options, opt)
					}
				}
				continue // дальше ехать некуда — мы на месте
			}
			visited[next] = true
			walk(step, next, visited)
			delete(visited, next)
		}
	}
	walk(nil, from, map[string]bool{from: true, to: true})

	// выигрыш считаем против лучшего прямого груза
	baseline := 0.0
	if res.BestDirect != nil {
		baseline = res.BestDirect.TotalUSD
	}
	for _, o := range res.Options {
		o.GainUSD = o.TotalUSD - baseline
	}

	// сперва варианты с полностью известной ценой и большей суммой,
	// среди равных — тот, где меньше крюк
	sort.SliceStable(res.Options, func(i, j int) bool {
		a, b := res.Options[i], res.Options[j]
		if a.AllPriced != b.AllPriced {
			return a.AllPriced
		}
		if a.TotalUSD != b.TotalUSD {
			return a.TotalUSD > b.TotalUSD
		}
		return a.DetourKm < b.DetourKm
	})
	if len(res.Options) > p.Limit {
		res.Options = res.Options[:p.Limit]
	}
	return res, nil
}

func buildOption(legs []RouteLeg, directKm float64) *RouteOption {
	if len(legs) == 0 {
		return nil
	}
	opt := &RouteOption{Legs: legs, AllPriced: true}
	for _, l := range legs {
		opt.TotalUSD += l.PriceUSD
		opt.TotalKm += l.Km
		if !l.Price.Known() {
			opt.AllPriced = false
		}
	}
	if directKm > 0 && opt.TotalKm > 0 {
		opt.DetourKm = opt.TotalKm - directKm
		if opt.DetourKm < 0 {
			opt.DetourKm = 0
		}
	}
	return opt
}
