package board

import (
	"context"
	"sync"
	"time"

	"github.com/truck-delivery/platform/internal/domain/entity"
	"github.com/truck-delivery/platform/internal/domain/repository"
	"github.com/truck-delivery/platform/pkg/geo"
)

// Объявления пишет в базу отдельный бот, а маршрут и кузов в них разбирает ИИ.
// Он оставляет незнакомые районы как в тексте ("To‘raqo‘rg‘on") и иногда
// путает город ("Shahrisabzga" → Самарканд). Здесь сверяем разбор с текстом.

const (
	refineEvery = 20 * time.Second
	refineBack  = 14 * 24 * time.Hour // при запуске проходим и по уже собранным
	refineLimit = 2000
	// created_at ставит база в момент записи, но транзакции завершаются не по порядку
	refineOverlap = 30 * time.Second
)

// refine исправляет разбор по тексту объявления. true – что-то изменилось.
func refine(a *entity.BoardAd) bool {
	was := *a
	a.FromRegion, a.ToRegion = geo.FixRoute(a.FromRegion, a.ToRegion, a.OriginalText)
	if a.FromRegion != was.FromRegion {
		a.FromCountry = country(a.FromRegion, a.FromCountry)
	}
	if a.ToRegion != was.ToRegion {
		a.ToCountry = country(a.ToRegion, a.ToCountry)
	}
	a.FromRegion, a.ToRegion, a.FromCountry, a.ToCountry = geo.FillAbroad(a.FromRegion, a.ToRegion, a.FromCountry, a.ToCountry, a.OriginalText)
	// Слова машин ведут в админке: бот знает только прежние кузова и путает их.
	a.VehicleType = entity.VehicleFor(a.OriginalText, a.VehicleType)
	return a.FromRegion != was.FromRegion || a.ToRegion != was.ToRegion || a.FromCountry != was.FromCountry ||
		a.ToCountry != was.ToCountry || a.VehicleType != was.VehicleType
}

func country(region, was string) string {
	if geo.KnownRegion(region) && !geo.Abroad(region) {
		return "UZ"
	}
	return was
}

// Refiner проверяет новые объявления.
type Refiner struct {
	repo  repository.BoardRepository
	onErr func(error)
	mu    sync.Mutex
	since time.Time
}

func NewRefiner(repo repository.BoardRepository, onErr func(error)) *Refiner {
	return &Refiner{repo: repo, onErr: onErr, since: time.Now().Add(-refineBack)}
}

// Run – один проход, возвращает число исправленных объявлений.
func (r *Refiner) Run(ctx context.Context) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	fixed := 0
	for {
		ads, err := r.repo.ListAdsSince(ctx, r.since, refineLimit)
		if err != nil {
			r.onErr(err)
			return fixed
		}
		for _, a := range ads {
			if !refine(a) {
				continue
			}
			if err := r.repo.UpdateAdParsed(ctx, a); err != nil {
				r.onErr(err)
				continue
			}
			fixed++
		}
		if len(ads) == 0 {
			return fixed
		}
		last := ads[len(ads)-1].CreatedAt
		if len(ads) == refineLimit && last.After(r.since) {
			r.since = last
			continue
		}
		if next := last.Add(-refineOverlap); next.After(r.since) {
			r.since = next
		}
		return fixed
	}
}

// Start проверяет объявления сразу и дальше каждые двадцать секунд.
func (r *Refiner) Start(ctx context.Context, onFixed func(int)) {
	go func() {
		t := time.NewTicker(refineEvery)
		defer t.Stop()
		for {
			if n := r.Run(ctx); n > 0 {
				onFixed(n)
			}
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			}
		}
	}()
}
