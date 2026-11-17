package board

import (
	"sort"

	"github.com/truck-delivery/platform/pkg/geo"
)

// Координаты центров областей. Нужны, чтобы оценить крюк: насколько длиннее
// путь через промежуточный регион по сравнению с прямой дорогой.
// Точность до центра области достаточна — решение принимает водитель,
// а не навигатор.
var regionCoords = geo.RegionCoords

// distanceKm — расстояние по дороге между центрами областей (общий справочник pkg/geo).
func distanceKm(a, b string) float64 { return geo.RoadKm(a, b) }

// KnownRegion — есть ли область в справочнике координат.
func KnownRegion(r string) bool {
	_, ok := regionCoords[r]
	return ok
}

// corridorRegions — области, через которые есть смысл заезжать по пути из A в B:
// заезд удлиняет дорогу не больше чем на maxDetourKm. Набор нужен, чтобы
// запрашивать из базы только нужный коридор, а не всю доску.
//
// Если координат одной из точек нет, вернём только сами A и B: без геометрии
// отбирать промежуточные области не по чему.
func corridorRegions(from, to string, maxDetourKm float64) []string {
	out := []string{from, to}
	direct := distanceKm(from, to)
	if direct <= 0 {
		return out
	}
	for r := range regionCoords {
		if r == from || r == to {
			continue
		}
		via := distanceKm(from, r) + distanceKm(r, to)
		if via <= 0 {
			continue
		}
		if via-direct <= maxDetourKm {
			out = append(out, r)
		}
	}
	// порядок обхода карты в Go случайный — сортируем, чтобы запрос к базе
	// был одинаковым от вызова к вызову
	sort.Strings(out[2:])
	return out
}
