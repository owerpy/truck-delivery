package engage

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"

	"github.com/truck-delivery/platform/internal/domain/entity"
	"github.com/truck-delivery/platform/pkg/adtext"
)

// Грузы с доски объявлений по «Моим маршрутам».
//
// На доску приходят тысячи объявлений в день из Telegram-каналов — это главный
// поток грузов, пока заказчиков в приложении мало. Водитель с маршрутом
// «Ташкент → Москва» получает уведомление о новых грузах по нему, но не
// спам: одно сообщение не чаще раза в boardAlertGap, ночью тишина, за сутки
// не больше boardAlertDailyCap сообщений, одинаковые объявления из разных
// каналов считаются одним грузом.

const (
	boardAlertTick     = 2 * time.Minute
	boardAlertGap      = 20 * time.Minute // не чаще одного сообщения на водителя
	boardAlertDailyCap = 12               // сообщений о доске в сутки на водителя
	boardAlertKeep     = 6 * time.Hour    // сколько держать неотправленный груз
	boardAlertMaxQueue = 20               // столько последних грузов помним на водителя
	boardAlertShow     = 3                // столько грузов перечисляем в сообщении
	boardQuietFrom     = 23               // с 23:00
	boardQuietTo       = 7                // до 07:00 по Ташкенту не беспокоим
	boardDedupKeep     = 6 * time.Hour
)

type pendingAd struct {
	ad *entity.BoardAd
	at time.Time
}

// boardAlerts — состояние рассылки: курсор по доске, очереди и счётчики.
// Держится в памяти: потеря очереди при перезапуске — это максимум одно
// пропущенное сообщение, а не повторная рассылка.
type boardAlerts struct {
	mu       sync.Mutex
	cursor   time.Time
	seen     map[string]time.Time // ключ груза → когда видели (дубли из разных каналов)
	queue    map[uuid.UUID][]pendingAd
	lastSent map[uuid.UUID]time.Time
	daySent  map[uuid.UUID]int
	day      string
}

func newBoardAlerts(start time.Time) *boardAlerts {
	return &boardAlerts{cursor: start, seen: map[string]time.Time{}, queue: map[uuid.UUID][]pendingAd{},
		lastSent: map[uuid.UUID]time.Time{}, daySent: map[uuid.UUID]int{}}
}

// adKey — «тот же груз»: одинаковые направление, вес и телефон. Один и тот же
// груз диспетчеры рассылают в несколько каналов.
func adKey(a *entity.BoardAd) string {
	w := ""
	if a.WeightKg != nil {
		w = fmt.Sprintf("%.0f", *a.WeightKg)
	}
	phone := digitsOnly(a.ContactPhone)
	if len(phone) > 9 {
		phone = phone[len(phone)-9:]
	}
	if phone == "" {
		// без телефона склеиваем по тексту груза, иначе разные грузы слились бы в один
		phone = strings.ToLower(strings.TrimSpace(a.CargoDesc))
	}
	return strings.Join([]string{a.FromRegion, a.ToRegion, w, phone}, "|")
}

func digitsOnly(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// StartBoardAlerts запускает рассылку. Начинаем с текущего момента: после
// перезапуска не шлём пачку старых грузов.
// tick — как часто проверять доску (0 — по умолчанию, 2 минуты; меньше — для тестов).
func (s *Service) StartBoardAlerts(ctx context.Context, log *zap.Logger, tick time.Duration) {
	if tick <= 0 {
		tick = boardAlertTick
	}
	s.board = newBoardAlerts(s.now().Add(-tick))
	go func() {
		t := time.NewTicker(tick)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				n := s.RunBoardAlerts(ctx)
				if log != nil && n > 0 {
					log.Info("грузы с доски по маршрутам отправлены", zap.Int("водителей", n))
				}
			}
		}
	}()
}

// RunBoardAlerts — один проход: забрать новые грузы, разложить по водителям,
// отправить тем, кому можно. Возвращает число отправленных сообщений.
func (s *Service) RunBoardAlerts(ctx context.Context) int {
	if s.board == nil {
		s.board = newBoardAlerts(s.now().Add(-boardAlertTick))
	}
	b := s.board
	if s.BeforeBoard != nil {
		s.BeforeBoard(ctx)
	}
	ads, err := s.repo.NewBoardCargo(ctx, b.cursor, 1000)
	if err == nil {
		s.collectBoardAds(ctx, ads)
	}
	return s.flushBoardAlerts(ctx)
}

func (s *Service) collectBoardAds(ctx context.Context, ads []*entity.BoardAd) {
	b := s.board
	now := s.now()
	for _, a := range ads {
		b.mu.Lock()
		if a.CreatedAt.After(b.cursor) {
			b.cursor = a.CreatedAt
		}
		key := adKey(a)
		if at, dup := b.seen[key]; dup && now.Sub(at) < boardDedupKeep {
			b.mu.Unlock()
			continue
		}
		b.seen[key] = now
		b.mu.Unlock()

		// без направления подписку не сопоставить — такой груз пропускаем
		if a.FromRegion == "" && a.ToRegion == "" {
			continue
		}
		users, err := s.repo.MatchRouteUsersForAd(ctx, a, 500)
		if err != nil {
			continue
		}
		b.mu.Lock()
		for _, u := range users {
			q := append(b.queue[u], pendingAd{ad: a, at: now})
			if len(q) > boardAlertMaxQueue {
				q = q[len(q)-boardAlertMaxQueue:]
			}
			b.queue[u] = q
		}
		b.mu.Unlock()
	}
	// чистим память от старых ключей
	b.mu.Lock()
	for k, at := range b.seen {
		if now.Sub(at) > boardDedupKeep {
			delete(b.seen, k)
		}
	}
	b.mu.Unlock()
}

func (s *Service) quietNow() bool {
	h := s.now().In(s.loc).Hour()
	return h >= boardQuietFrom || h < boardQuietTo
}

func (s *Service) flushBoardAlerts(ctx context.Context) int {
	b := s.board
	now := s.now()
	day := now.In(s.loc).Format("2006-01-02")

	type job struct {
		user uuid.UUID
		ads  []*entity.BoardAd
	}
	var jobs []job

	b.mu.Lock()
	if b.day != day {
		b.day, b.daySent = day, map[uuid.UUID]int{}
	}
	quiet := s.quietNow()
	for u, q := range b.queue {
		// выкидываем протухшие грузы — их уже, скорее всего, забрали
		fresh := q[:0]
		for _, p := range q {
			if now.Sub(p.at) <= boardAlertKeep {
				fresh = append(fresh, p)
			}
		}
		if len(fresh) == 0 {
			delete(b.queue, u)
			continue
		}
		b.queue[u] = fresh
		if quiet || now.Sub(b.lastSent[u]) < boardAlertGap || b.daySent[u] >= boardAlertDailyCap {
			continue
		}
		ads := make([]*entity.BoardAd, 0, len(fresh))
		for i := len(fresh) - 1; i >= 0; i-- { // свежие сверху
			ads = append(ads, fresh[i].ad)
		}
		jobs = append(jobs, job{user: u, ads: ads})
		delete(b.queue, u)
		b.lastSent[u] = now
		b.daySent[u]++
	}
	b.mu.Unlock()

	if s.notify == nil {
		return 0
	}
	for _, j := range jobs {
		title, body, data := BoardAlertMessage(j.ads)
		s.notify.NotifyUser(ctx, j.user, title, body, data)
	}
	return len(jobs)
}

// BoardAlertMessage — текст уведомления: до трёх грузов и «ещё N».
// Один груз — кнопка открывает его, несколько — доску.
func BoardAlertMessage(ads []*entity.BoardAd) (title, body string, data map[string]string) {
	n := len(ads)
	if n == 1 {
		title = "📦 Новый груз по вашему маршруту"
	} else {
		title = "📦 " + plural(n, "новый груз", "новых груза", "новых грузов") + " по вашим маршрутам"
	}
	var lines []string
	for i, a := range ads {
		if i == boardAlertShow {
			break
		}
		lines = append(lines, "• "+BoardAdLine(a))
	}
	if n > boardAlertShow {
		lines = append(lines, "и ещё "+plural(n-boardAlertShow, "груз", "груза", "грузов")+" на доске")
	}
	body = strings.Join(lines, "\n")
	data = map[string]string{"type": "board", "open": "board"}
	if n == 1 {
		data["open"] = "ad:" + ads[0].ID.String()
	}
	return title, body, data
}

// BoardAdLine — «Ташкент → Москва · 20 т · Фура (тент) · 6,5 млн».
func BoardAdLine(a *entity.BoardAd) string {
	parts := []string{Place(a.FromCountry, a.FromRegion) + " → " + Place(a.ToCountry, a.ToRegion)}
	if a.WeightKg != nil && *a.WeightKg > 0 {
		parts = append(parts, Tons(*a.WeightKg)+" т")
	}
	if a.VehicleType != "" {
		parts = append(parts, VehicleLabel(a.VehicleType))
	}
	if p := strings.TrimSpace(adtext.Price(a.PriceText)); p != "" {
		parts = append(parts, p)
	}
	return strings.Join(parts, " · ")
}
