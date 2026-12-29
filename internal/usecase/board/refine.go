package board

import (
	"context"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/truck-delivery/platform/internal/domain/entity"
	"github.com/truck-delivery/platform/internal/domain/repository"
	"github.com/truck-delivery/platform/pkg/adparse"
	"github.com/truck-delivery/platform/pkg/adtext"
	"github.com/truck-delivery/platform/pkg/geo"
)

// Объявления пишет в базу отдельный бот, а маршрут и кузов в них разбирает ИИ.
// Он оставляет незнакомые районы как в тексте ("To‘raqo‘rg‘on") и иногда
// путает город ("Shahrisabzga" → Самарканд), а пост с тремя грузами сводит в один.
// Здесь сверяем разбор с текстом.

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
	parts := adparse.Split(a.OriginalText)
	if parts != nil {
		// ИИ смешал грузы поста: в этой строке оставляем первый и читаем его заново
		p := parts[0]
		route(a, p.Route)
		a.CargoDesc, a.PriceText, a.VehicleType, a.WeightKg, a.ContactPhone = "", "", "", nil, p.Phone
		details(a, p.Text)
	} else {
		fixRoute(a)
		details(a, a.OriginalText)
	}
	return a.Kind != was.Kind || a.FromRegion != was.FromRegion || a.ToRegion != was.ToRegion || a.FromCountry != was.FromCountry ||
		a.ToCountry != was.ToCountry || a.VehicleType != was.VehicleType || a.CargoDesc != was.CargoDesc || a.PriceText != was.PriceText ||
		a.ContactPhone != was.ContactPhone || weight(a.WeightKg) != weight(was.WeightKg)
}

// others – остальные грузы и машины поста, каждый отдельным объявлением.
func others(a *entity.BoardAd) []*entity.BoardAd {
	parts := adparse.Split(a.OriginalText)
	var out []*entity.BoardAd
	for i := 1; i < len(parts); i++ {
		p := parts[i]
		b := &entity.BoardAd{
			ID: uuid.New(), Kind: entity.BoardKindCargo, ContactPhone: p.Phone, Lang: a.Lang, DateText: "",
			OriginalText: p.Text, SourceChannel: a.SourceChannel, SourceLink: a.SourceLink, PostedAt: a.PostedAt, CreatedAt: a.CreatedAt,
		}
		if b.ContactPhone == "" {
			b.ContactUsername = a.ContactUsername
		}
		route(b, p.Route)
		details(b, p.Text)
		out = append(out, b)
	}
	return out
}

func route(a *entity.BoardAd, p geo.Pair) {
	a.FromRegion, a.FromCountry = p.From.Region, p.From.Country
	a.ToRegion, a.ToCountry = p.To.Region, p.To.Country
}

func fixRoute(a *entity.BoardAd) {
	// Маршрут в тексте один и назван ясно – верим ему, а не ИИ.
	if ps := geo.Pairs(a.OriginalText); len(ps) == 1 {
		route(a, ps[0])
		return
	}
	from, to := a.FromRegion, a.ToRegion
	a.FromRegion, a.ToRegion = geo.FixRoute(from, to, a.OriginalText)
	if a.FromRegion != from {
		a.FromCountry = country(a.FromRegion, a.FromCountry)
	}
	if a.ToRegion != to {
		a.ToCountry = country(a.ToRegion, a.ToCountry)
	}
	a.FromRegion, a.ToRegion, a.FromCountry, a.ToCountry = geo.FillAbroad(a.FromRegion, a.ToRegion, a.FromCountry, a.ToCountry, a.OriginalText)
	a.FromRegion, a.ToRegion = geo.FarName(a.FromRegion, a.OriginalText), geo.FarName(a.ToRegion, a.OriginalText)
}

// details – всё, кроме маршрута: груз, вес, цена, кузов, телефон.
func details(a *entity.BoardAd, text string) {
	if a.Kind == entity.BoardKindCargo && adparse.IsOffer(text) {
		a.Kind = entity.BoardKindTruck
	}
	kg := adparse.FixWeight(text, weight(a.WeightKg))
	if a.Kind == entity.BoardKindTruck { // "7 tonnali Isuzu" – сколько берёт машина, а не вес груза
		kg = adparse.Capacity(text)
	}
	a.WeightKg = nil
	if kg > 0 {
		a.WeightKg = &kg
	}
	a.CargoDesc = adparse.Cargo(text, a.CargoDesc)
	a.PriceText = adparse.Price(text, a.PriceText, a.FromCountry != "UZ" || a.ToCountry != "UZ")
	// Слова машин ведут в админке: бот знает только прежние кузова и путает их.
	a.VehicleType = adparse.Vehicle(text, entity.VehicleFor(text, a.VehicleType), kg)
	if a.ContactPhone == "" {
		a.ContactPhone = adtext.Phone(text)
	}
}

func weight(p *float64) float64 {
	if p == nil {
		return 0
	}
	return *p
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
			for _, b := range others(a) {
				// повторный проход ничего не добавит: текст груза в базе уже есть
				added, err := r.repo.AddAdPart(ctx, b)
				if err != nil {
					r.onErr(err)
				} else if added {
					fixed++
				}
			}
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
		if n, err := r.repo.HideRepeats(ctx); err != nil {
			r.onErr(err)
		} else {
			fixed += n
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
