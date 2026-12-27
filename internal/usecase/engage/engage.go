// Package engage — то, ради чего пользователь открывает приложение каждый день:
// подходящие грузы по его маршрутам, обратный груз, заработок и цель недели,
// постоянные водители и частые маршруты заказчика, отчёт за месяц, утренняя сводка.
package engage

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/truck-delivery/platform/internal/domain/entity"
	"github.com/truck-delivery/platform/internal/domain/repository"
	"github.com/truck-delivery/platform/pkg/geo"
)

// Ошибки ввода — их текст показывается пользователю как есть.
var (
	ErrTooManyRoutes  = errors.New("можно сохранить не больше 10 маршрутов")
	ErrEmptyRoute     = errors.New("укажите, откуда или куда вы возите")
	ErrUnknownRegion  = errors.New("неизвестная область")
	ErrUnknownCountry = errors.New("неизвестная страна")
	ErrUnknownVehicle = errors.New("неизвестный тип кузова")
	ErrNotWorkedWith  = errors.New("в избранное можно добавить водителя, с которым уже был рейс")
	ErrBadGoal        = errors.New("цель недели — от 0 до 1 000 000 000 сум")
)

const (
	MaxRoutes       = 10
	notifyLimit     = 300 // не больше стольких уведомлений на одну заявку
	returnRadiusKm  = 150 // обратный груз ищем в радиусе от точки выгрузки
	frequentDays    = 180
	digestHour      = 8 // утренняя сводка в 08:00 по Ташкенту
	digestFreshDays = 3
)

var countries = map[string]bool{"UZ": true, "RU": true, "KZ": true, "TJ": true, "TM": true, "KG": true}

// Notifier — отправка push и сообщения в Telegram (notification.UseCase).
type Notifier interface {
	NotifyUser(ctx context.Context, userID uuid.UUID, title, body string, data map[string]string)
}

type Service struct {
	repo     repository.EngageRepository
	users    repository.UserRepository
	drivers  repository.DriverRepository
	fleets   repository.FleetRepository
	vehicles repository.VehicleRepository
	ratings  repository.RatingRepository
	notify   Notifier
	loc      *time.Location
	now      func() time.Time
	board    *boardAlerts // рассылка грузов с доски по маршрутам

	// BeforeBoard, если задан, выполняется перед каждым чтением новых грузов: сверка их маршрутов.
	BeforeBoard func(context.Context)
}

func New(repo repository.EngageRepository, users repository.UserRepository, drivers repository.DriverRepository,
	fleets repository.FleetRepository, vehicles repository.VehicleRepository, ratings repository.RatingRepository,
	notify Notifier) *Service {
	loc, err := time.LoadLocation("Asia/Tashkent")
	if err != nil {
		loc = time.FixedZone("UZT", 5*3600)
	}
	return &Service{repo: repo, users: users, drivers: drivers, fleets: fleets, vehicles: vehicles,
		ratings: ratings, notify: notify, loc: loc, now: time.Now}
}

// ─── Мои маршруты ───────────────────────────────────────────────────────────

type RouteInput struct {
	FromCountry string `json:"from_country"`
	FromRegion  string `json:"from_region"`
	ToCountry   string `json:"to_country"`
	ToRegion    string `json:"to_region"`
	VehicleType string `json:"vehicle_type"`
}

func (s *Service) ListRoutes(ctx context.Context, userID uuid.UUID) ([]*entity.RouteSubscription, error) {
	return s.repo.ListRoutes(ctx, userID)
}

func (s *Service) AddRoute(ctx context.Context, userID uuid.UUID, in RouteInput) (*entity.RouteSubscription, error) {
	in.FromCountry = strings.ToUpper(strings.TrimSpace(in.FromCountry))
	in.ToCountry = strings.ToUpper(strings.TrimSpace(in.ToCountry))
	in.FromRegion = strings.TrimSpace(in.FromRegion)
	in.ToRegion = strings.TrimSpace(in.ToRegion)
	in.VehicleType = strings.TrimSpace(in.VehicleType)
	if err := validateRoute(in); err != nil {
		return nil, err
	}
	existing, err := s.repo.ListRoutes(ctx, userID)
	if err != nil {
		return nil, err
	}
	if len(existing) >= MaxRoutes {
		return nil, ErrTooManyRoutes
	}
	for _, e := range existing {
		if e.FromCountry == in.FromCountry && e.FromRegion == in.FromRegion && e.ToCountry == in.ToCountry &&
			e.ToRegion == in.ToRegion && e.VehicleType == in.VehicleType {
			if !e.IsActive {
				if err := s.repo.SetRouteActive(ctx, userID, e.ID, true); err != nil {
					return nil, err
				}
				e.IsActive = true
			}
			return e, nil // такой маршрут уже есть — не дублируем
		}
	}
	r := &entity.RouteSubscription{
		ID: uuid.New(), UserID: userID,
		FromCountry: in.FromCountry, FromRegion: in.FromRegion,
		ToCountry: in.ToCountry, ToRegion: in.ToRegion,
		VehicleType: in.VehicleType, IsActive: true, CreatedAt: s.now(),
	}
	return r, s.repo.CreateRoute(ctx, r)
}

func validateRoute(in RouteInput) error {
	if in.FromCountry == "" && in.FromRegion == "" && in.ToCountry == "" && in.ToRegion == "" {
		return ErrEmptyRoute
	}
	for _, c := range []string{in.FromCountry, in.ToCountry} {
		if c != "" && !countries[c] {
			return ErrUnknownCountry
		}
	}
	for _, r := range []string{in.FromRegion, in.ToRegion} {
		if r != "" && !geo.KnownRegion(r) {
			return fmt.Errorf("%w: %s", ErrUnknownRegion, r)
		}
	}
	if in.VehicleType != "" && !entity.VehicleType(in.VehicleType).Valid() {
		return ErrUnknownVehicle
	}
	return nil
}

func (s *Service) SetRouteActive(ctx context.Context, userID, id uuid.UUID, on bool) error {
	return s.repo.SetRouteActive(ctx, userID, id, on)
}

func (s *Service) DeleteRoute(ctx context.Context, userID, id uuid.UUID) error {
	return s.repo.DeleteRoute(ctx, userID, id)
}

// ─── Новая заявка → подходящим водителям и автопаркам ─────────────────────────

// OnOrderCreated рассылает заявку: сначала постоянным водителям заказчика,
// затем всем, у кого маршрут подходит. Возвращает, сколько человек уведомлено.
func (s *Service) OnOrderCreated(ctx context.Context, o *entity.Order, notifyFavorites bool) (favorites, routes int) {
	if o == nil || s.notify == nil {
		return 0, 0
	}
	sent := map[uuid.UUID]bool{o.CustomerID: true}
	line := OrderLine(o)
	data := map[string]string{"type": "new_order", "order_id": o.ID.String(), "open": "order:" + o.ID.String()}

	if notifyFavorites {
		ids, err := s.repo.FavoriteDriverUserIDs(ctx, o.CustomerID)
		if err == nil {
			who := "Ваш постоянный заказчик"
			if s.users != nil {
				if u, uerr := s.users.GetByID(ctx, o.CustomerID); uerr == nil && u != nil && u.FullName != "" {
					who = displayCompany(u)
				}
			}
			for _, id := range ids {
				if sent[id] {
					continue
				}
				sent[id] = true
				s.notify.NotifyUser(ctx, id, "⭐ "+who+" ищет машину", line, data)
				favorites++
			}
		}
	}
	ids, err := s.repo.MatchRouteUsers(ctx, o, o.CustomerID, notifyLimit)
	if err != nil {
		return favorites, 0
	}
	for _, id := range ids {
		if sent[id] {
			continue
		}
		sent[id] = true
		s.notify.NotifyUser(ctx, id, "🚛 Новый груз по вашему маршруту", line, data)
		routes++
	}
	return favorites, routes
}

func displayCompany(u *entity.User) string {
	if u.CompanyName != nil && strings.TrimSpace(*u.CompanyName) != "" {
		return strings.TrimSpace(*u.CompanyName)
	}
	return u.FullName
}

// OrderLine — короткая строка заявки для уведомления.
func OrderLine(o *entity.Order) string {
	parts := []string{Place(o.FromCountry, o.FromRegion) + " → " + Place(o.ToCountry, o.ToRegion)}
	if o.WeightKg > 0 {
		parts = append(parts, Tons(o.WeightKg)+" т")
	}
	parts = append(parts, VehicleLabel(string(o.VehicleTypeReq)))
	if o.TotalCost != nil && *o.TotalCost > 0 {
		parts = append(parts, Money(*o.TotalCost))
	} else {
		parts = append(parts, "договорная")
	}
	return strings.Join(parts, " · ")
}

// ─── Обратный груз ───────────────────────────────────────────────────────────

type ReturnLoad struct {
	Order    *entity.Order `json:"-"`
	PickupKm int           `json:"pickup_km"` // от точки выгрузки текущего рейса до погрузки
	GoesHome bool          `json:"goes_home"` // везёт обратно, туда, откуда выехали
}

// ReturnLoads — заявки, которые можно взять после выгрузки, чтобы не ехать пустым.
// Сначала те, что идут домой, затем ближайшие к точке выгрузки, затем дороже.
func (s *Service) ReturnLoads(ctx context.Context, from *entity.Order, home string, limit int) ([]ReturnLoad, error) {
	if from == nil {
		return nil, nil
	}
	if home == "" {
		home = from.FromRegion
	}
	near := NearRegions(from.ToRegion, returnRadiusKm)
	orders, err := s.repo.SearchingOrders(ctx, near, 100)
	if err != nil {
		return nil, err
	}
	return RankReturnLoads(from, home, orders, limit), nil
}

// NearRegions — область и все области в радиусе km по дороге.
func NearRegions(region string, km float64) []string {
	out := []string{}
	if region != "" {
		out = append(out, region)
	}
	if !geo.KnownRegion(region) {
		return out
	}
	for r := range geo.RegionCoords {
		if r != region && geo.RoadKm(region, r) <= km {
			out = append(out, r)
		}
	}
	sort.Strings(out[1:])
	return out
}

// RankReturnLoads — чистая функция ранжирования (покрыта тестами).
func RankReturnLoads(from *entity.Order, home string, orders []*entity.Order, limit int) []ReturnLoad {
	var out []ReturnLoad
	for _, o := range orders {
		if o.ID == from.ID {
			continue
		}
		out = append(out, ReturnLoad{
			Order:    o,
			PickupKm: int(math.Round(geo.RoadKm(from.ToRegion, o.FromRegion))),
			GoesHome: home != "" && o.ToRegion == home,
		})
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.GoesHome != b.GoesHome {
			return a.GoesHome
		}
		if a.PickupKm != b.PickupKm {
			return a.PickupKm < b.PickupKm
		}
		return cost(a.Order) > cost(b.Order)
	})
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out
}

func cost(o *entity.Order) float64 {
	if o.TotalCost == nil {
		return 0
	}
	return *o.TotalCost
}

// SuggestReturnLoads — после принятия и после доставки подсказываем водителю обратный груз.
func (s *Service) SuggestReturnLoads(ctx context.Context, driverUserID uuid.UUID, o *entity.Order, event string) int {
	if s.notify == nil || o == nil {
		return 0
	}
	loads, err := s.ReturnLoads(ctx, o, o.FromRegion, 50)
	if err != nil || len(loads) == 0 {
		return 0
	}
	home := 0
	for _, l := range loads {
		if l.GoesHome {
			home++
		}
	}
	title := "↩️ Не возвращайтесь пустым"
	if event == "completed" {
		title = "✅ Рейс завершён — есть груз рядом"
	}
	body := fmt.Sprintf("%s и рядом: %s", Place(o.ToCountry, o.ToRegion), plural(len(loads), "груз", "груза", "грузов"))
	if home > 0 {
		body += fmt.Sprintf(" · %d обратно домой (%s)", home, Place(o.FromCountry, o.FromRegion))
	}
	s.notify.NotifyUser(ctx, driverUserID, title, body,
		map[string]string{"type": "return_loads", "order_id": o.ID.String(), "open": "return:" + o.ID.String()})
	return len(loads)
}
