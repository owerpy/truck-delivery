package engage

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/truck-delivery/platform/internal/domain/entity"
	domainerrors "github.com/truck-delivery/platform/internal/domain/errors"
)

var tz = time.FixedZone("UZT", 5*3600)

// ─── фейковое хранилище ─────────────────────────────────────────────────────

type fakeRepo struct {
	routes    []*entity.RouteSubscription
	searching []*entity.Order
	favUsers  []uuid.UUID
	worked    map[uuid.UUID]int
	favs      map[uuid.UUID]bool
	open      map[uuid.UUID]int
	claimed   map[string]bool
	digestOff map[uuid.UUID]bool
	goal      float64
	board     []*entity.BoardAd  // грузы доски для NewBoardCargo
	boardOff  map[uuid.UUID]bool // кто выключил уведомления о доске
	// доверие и «рынок»
	trust     map[uuid.UUID]entity.DriverTrust
	online    int
	medRegion map[string][2]float64 // регион → {медиана, n}
	docs      map[uuid.UUID]string  // id документа → статус
	docOwner  uuid.UUID
}

func newFake() *fakeRepo {
	return &fakeRepo{worked: map[uuid.UUID]int{}, favs: map[uuid.UUID]bool{}, open: map[uuid.UUID]int{},
		claimed: map[string]bool{}, digestOff: map[uuid.UUID]bool{}, boardOff: map[uuid.UUID]bool{}}
}

func (f *fakeRepo) ListRoutes(_ context.Context, u uuid.UUID) ([]*entity.RouteSubscription, error) {
	var out []*entity.RouteSubscription
	for _, r := range f.routes {
		if r.UserID == u {
			out = append(out, r)
		}
	}
	return out, nil
}
func (f *fakeRepo) CreateRoute(_ context.Context, s *entity.RouteSubscription) error {
	f.routes = append(f.routes, s)
	return nil
}
func (f *fakeRepo) SetRouteActive(_ context.Context, u, id uuid.UUID, on bool) error {
	for _, r := range f.routes {
		if r.ID == id && r.UserID == u {
			r.IsActive = on
			return nil
		}
	}
	return errors.New("not found")
}
func (f *fakeRepo) DeleteRoute(context.Context, uuid.UUID, uuid.UUID) error { return nil }
func (f *fakeRepo) MatchRouteUsers(_ context.Context, o *entity.Order, exclude uuid.UUID, limit int) ([]uuid.UUID, error) {
	seen := map[uuid.UUID]bool{}
	var out []uuid.UUID
	for _, r := range f.routes {
		if r.UserID != exclude && r.Matches(o) && !seen[r.UserID] {
			seen[r.UserID] = true
			out = append(out, r.UserID)
		}
	}
	return out, nil
}
func (f *fakeRepo) UsersWithRoutes(context.Context) ([]uuid.UUID, error) {
	seen := map[uuid.UUID]bool{}
	var out []uuid.UUID
	for _, r := range f.routes {
		if r.IsActive && !seen[r.UserID] {
			seen[r.UserID] = true
			out = append(out, r.UserID)
		}
	}
	return out, nil
}
func (f *fakeRepo) CountOpenForUser(_ context.Context, u uuid.UUID, _ time.Time) (int, error) {
	return f.open[u], nil
}
func (f *fakeRepo) SearchingOrders(_ context.Context, regions []string, _ int) ([]*entity.Order, error) {
	in := map[string]bool{}
	for _, r := range regions {
		in[r] = true
	}
	var out []*entity.Order
	for _, o := range f.searching {
		if in[o.FromRegion] {
			out = append(out, o)
		}
	}
	return out, nil
}
func (f *fakeRepo) CompletedTrips(context.Context, []uuid.UUID, time.Time) ([]entity.TripEarning, error) {
	return nil, nil
}
func (f *fakeRepo) CustomerOrders(context.Context, uuid.UUID, time.Time) ([]entity.CustomerOrderRow, error) {
	return nil, nil
}
func (f *fakeRepo) DriversWorkedWith(context.Context, uuid.UUID) (map[uuid.UUID]int, error) {
	return f.worked, nil
}
func (f *fakeRepo) ListFavorites(context.Context, uuid.UUID) ([]*entity.FavoriteDriver, error) {
	return nil, nil
}
func (f *fakeRepo) AddFavorite(_ context.Context, _, d uuid.UUID) error { f.favs[d] = true; return nil }
func (f *fakeRepo) RemoveFavorite(_ context.Context, _, d uuid.UUID) error {
	delete(f.favs, d)
	return nil
}
func (f *fakeRepo) FavoriteDriverUserIDs(context.Context, uuid.UUID) ([]uuid.UUID, error) {
	return f.favUsers, nil
}
func (f *fakeRepo) GetEngagement(_ context.Context, u uuid.UUID) (*entity.Engagement, error) {
	return &entity.Engagement{UserID: u, WeeklyGoalUZS: f.goal, DigestEnabled: !f.digestOff[u]}, nil
}
func (f *fakeRepo) SetWeeklyGoal(_ context.Context, _ uuid.UUID, g float64) error {
	f.goal = g
	return nil
}
func (f *fakeRepo) SetDigestEnabled(_ context.Context, u uuid.UUID, on bool) error {
	f.digestOff[u] = !on
	return nil
}
func (f *fakeRepo) SetBoardAlerts(_ context.Context, u uuid.UUID, on bool) error {
	f.boardOff[u] = !on
	return nil
}
func (f *fakeRepo) NewBoardCargo(_ context.Context, since time.Time, _ int) ([]*entity.BoardAd, error) {
	var out []*entity.BoardAd
	for _, a := range f.board {
		if a.CreatedAt.After(since) {
			out = append(out, a)
		}
	}
	return out, nil
}
func (f *fakeRepo) MatchRouteUsersForAd(_ context.Context, a *entity.BoardAd, _ int) ([]uuid.UUID, error) {
	seen := map[uuid.UUID]bool{}
	var out []uuid.UUID
	for _, r := range f.routes {
		ok := r.IsActive && !f.boardOff[r.UserID] &&
			(r.FromCountry == "" || r.FromCountry == a.FromCountry) && (r.FromRegion == "" || r.FromRegion == a.FromRegion) &&
			(r.ToCountry == "" || r.ToCountry == a.ToCountry) && (r.ToRegion == "" || r.ToRegion == a.ToRegion) &&
			(r.VehicleType == "" || a.VehicleType == "" || r.VehicleType == a.VehicleType)
		if ok && !seen[r.UserID] {
			seen[r.UserID] = true
			out = append(out, r.UserID)
		}
	}
	return out, nil
}
func (f *fakeRepo) ClaimDigest(_ context.Context, u uuid.UUID, day time.Time) (bool, error) {
	k := u.String() + day.Format("2006-01-02")
	if f.claimed[k] || f.digestOff[u] {
		return false, nil
	}
	f.claimed[k] = true
	return true, nil
}

type sentMsg struct {
	user  uuid.UUID
	title string
	body  string
	data  map[string]string
}
type fakeNotifier struct{ msgs []sentMsg }

func (n *fakeNotifier) NotifyUser(_ context.Context, u uuid.UUID, title, body string, data map[string]string) {
	n.msgs = append(n.msgs, sentMsg{u, title, body, data})
}

func svc(r *fakeRepo, n *fakeNotifier) *Service {
	s := New(r, nil, nil, nil, nil, nil, n)
	s.loc = tz
	return s
}

func money(v float64) *float64 { return &v }

// ─── тесты ──────────────────────────────────────────────────────────────────

func TestAddRouteValidation(t *testing.T) {
	r := newFake()
	s := svc(r, nil)
	u := uuid.New()
	ctx := context.Background()
	if _, err := s.AddRoute(ctx, u, RouteInput{}); !errors.Is(err, ErrEmptyRoute) {
		t.Fatalf("пустой маршрут должен отклоняться: %v", err)
	}
	if _, err := s.AddRoute(ctx, u, RouteInput{FromRegion: "Атлантида"}); !errors.Is(err, ErrUnknownRegion) {
		t.Fatalf("неизвестная область: %v", err)
	}
	if _, err := s.AddRoute(ctx, u, RouteInput{FromCountry: "XX"}); !errors.Is(err, ErrUnknownCountry) {
		t.Fatalf("неизвестная страна: %v", err)
	}
	if _, err := s.AddRoute(ctx, u, RouteInput{FromRegion: "Ташкент", VehicleType: "ufo"}); !errors.Is(err, ErrUnknownVehicle) {
		t.Fatalf("неизвестный кузов: %v", err)
	}
	a, err := s.AddRoute(ctx, u, RouteInput{FromCountry: "uz", FromRegion: " Ташкент ", ToCountry: "KZ", ToRegion: "Шымкент"})
	if err != nil || a.FromCountry != "UZ" || a.FromRegion != "Ташкент" {
		t.Fatalf("нормализация: %+v %v", a, err)
	}
	b, _ := s.AddRoute(ctx, u, RouteInput{FromCountry: "UZ", FromRegion: "Ташкент", ToCountry: "KZ", ToRegion: "Шымкент"})
	if b.ID != a.ID || len(r.routes) != 1 {
		t.Fatal("одинаковый маршрут не должен дублироваться")
	}
	regions := []string{"Самарканд", "Бухара", "Навои", "Андижан", "Фергана", "Наманган", "Хорезм", "Джизак", "Сырдарья"}
	for _, reg := range regions {
		if _, err := s.AddRoute(ctx, u, RouteInput{FromRegion: reg}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.AddRoute(ctx, u, RouteInput{FromRegion: "Кашкадарья"}); !errors.Is(err, ErrTooManyRoutes) {
		t.Fatalf("11-й маршрут должен отклоняться: %v", err)
	}
}

func TestOnOrderCreatedFavoritesFirstAndNoDuplicates(t *testing.T) {
	r := newFake()
	n := &fakeNotifier{}
	s := svc(r, n)
	customer, fav, both, other, offRoute := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	r.favUsers = []uuid.UUID{fav, both}
	r.routes = []*entity.RouteSubscription{
		{UserID: both, FromRegion: "Ташкент", IsActive: true},
		{UserID: other, FromCountry: "UZ", ToRegion: "Самарканд", IsActive: true},
		{UserID: offRoute, FromRegion: "Бухара", IsActive: true},
		{UserID: customer, FromRegion: "Ташкент", IsActive: true},
		{UserID: uuid.New(), FromRegion: "Ташкент", IsActive: false},
		{UserID: uuid.New(), FromRegion: "Ташкент", VehicleType: "refrigerator", IsActive: true},
	}
	o := &entity.Order{ID: uuid.New(), CustomerID: customer, FromCountry: "UZ", FromRegion: "Ташкент", ToCountry: "UZ",
		ToRegion: "Самарканд", WeightKg: 18000, VehicleTypeReq: "closed", TotalCost: money(3859000)}
	f, rt := s.OnOrderCreated(context.Background(), o, true)
	if f != 2 || rt != 1 {
		t.Fatalf("ждали 2 постоянных и 1 по маршруту, получили %d и %d", f, rt)
	}
	if n.msgs[0].user != fav || !strings.HasPrefix(n.msgs[0].title, "⭐") {
		t.Fatal("постоянные водители должны получить заявку первыми")
	}
	if n.msgs[2].user != other {
		t.Fatal("третьим — водитель с подходящим маршрутом")
	}
	if !strings.Contains(n.msgs[2].body, "Ташкент → Самарканд · 18 т · Фура (тент) · 3 859 000 сум") {
		t.Fatalf("текст уведомления: %q", n.msgs[2].body)
	}
	if n.msgs[2].data["open"] != "order:"+o.ID.String() {
		t.Fatal("в уведомлении должна быть ссылка на заявку")
	}
	n.msgs = nil
	_, rt = s.OnOrderCreated(context.Background(), o, false)
	if rt != 2 { // both + other, без постоянных
		t.Fatalf("без рассылки постоянным по маршруту двое, получили %d", rt)
	}
}

func TestReturnLoadsRanking(t *testing.T) {
	from := &entity.Order{ID: uuid.New(), FromRegion: "Ташкент", ToRegion: "Бухара"}
	near := &entity.Order{ID: uuid.New(), FromRegion: "Навои", ToRegion: "Андижан", TotalCost: money(9e6)}
	home := &entity.Order{ID: uuid.New(), FromRegion: "Навои", ToRegion: "Ташкент", TotalCost: money(2e6)}
	here := &entity.Order{ID: uuid.New(), FromRegion: "Бухара", ToRegion: "Самарканд", TotalCost: money(1e6)}
	here2 := &entity.Order{ID: uuid.New(), FromRegion: "Бухара", ToRegion: "Хорезм", TotalCost: money(5e6)}
	r := newFake()
	r.searching = []*entity.Order{near, home, here, here2, from,
		{ID: uuid.New(), FromRegion: "Андижан", ToRegion: "Ташкент"}} // далеко — не попадёт
	s := svc(r, nil)
	got, err := s.ReturnLoads(context.Background(), from, "", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 4 {
		t.Fatalf("ждали 4 груза рядом с Бухарой, получили %d", len(got))
	}
	if got[0].Order != home || !got[0].GoesHome {
		t.Fatal("первым — груз обратно в Ташкент")
	}
	if got[1].Order != here2 || got[2].Order != here {
		t.Fatal("затем — из самой Бухары, дорогой раньше дешёвого")
	}
	if got[3].Order != near || got[3].PickupKm <= 0 {
		t.Fatal("последним — из соседней области, с расстоянием до погрузки")
	}
}

func TestNearRegions(t *testing.T) {
	n := NearRegions("Бухара", 150)
	if n[0] != "Бухара" {
		t.Fatal("первой должна идти сама область")
	}
	has := map[string]bool{}
	for _, r := range n {
		has[r] = true
	}
	if !has["Навои"] || has["Ташкент"] {
		t.Fatalf("радиус 150 км от Бухары: %v", n)
	}
	if got := NearRegions("Атлантида", 150); len(got) != 1 {
		t.Fatal("неизвестная область — только она сама")
	}
}

func TestComputeEarningsWeekGoalAndDays(t *testing.T) {
	now := time.Date(2026, 11, 18, 15, 0, 0, 0, tz) // среда
	trip := func(day int, hour int, amount float64, from, to string) entity.TripEarning {
		return entity.TripEarning{OrderID: uuid.New(), FromCountry: "UZ", FromRegion: from, ToCountry: "UZ", ToRegion: to,
			Amount: amount, CompletedAt: time.Date(2026, 11, day, hour, 0, 0, 0, tz)}
	}
	trips := []entity.TripEarning{
		trip(18, 10, 4_000_000, "Ташкент", "Самарканд"), // ср
		trip(16, 23, 3_000_000, "Бухара", "Ташкент"),    // пн
		trip(15, 12, 2_000_000, "Ташкент", "Бухара"),    // вс прошлой недели
		trip(11, 9, 1_000_000, "Ташкент", "Бухара"),     // ср прошлой недели, до «того же момента»
		trip(12, 18, 500_000, "Ташкент", "Бухара"),      // чт прошлой недели — после
		trip(2, 9, 6_000_000, "Ташкент", "Бухара"),      // начало месяца
	}
	e := ComputeEarnings(trips, now, tz, 10_000_000)
	if e.Week.Earned != 7_000_000 || e.Week.Trips != 2 {
		t.Fatalf("неделя: %+v", e.Week)
	}
	if e.PrevWeek.Earned != 3_500_000 || e.PrevWeek.Trips != 3 {
		t.Fatalf("прошлая неделя: %+v", e.PrevWeek)
	}
	if e.Month.Trips != 6 || e.Month.Earned != 16_500_000 {
		t.Fatalf("месяц: %+v", e.Month)
	}
	if e.Days[0].Label != "Пн" || e.Days[0].Earned != 3_000_000 || e.Days[2].Earned != 4_000_000 {
		t.Fatalf("дни: %+v", e.Days)
	}
	if e.GoalPct != 70 || e.GoalLeft != 3_000_000 || e.TripsToGo != 2 {
		t.Fatalf("цель: %d%%, осталось %.0f, рейсов %d", e.GoalPct, e.GoalLeft, e.TripsToGo)
	}
	if e.WeekChange != 600 { // 7 млн против 1 млн к тому же моменту прошлой недели
		t.Fatalf("изменение к прошлой неделе: %d", e.WeekChange)
	}
	if e.BestRoute != "Ташкент → Бухара" {
		t.Fatalf("лучший маршрут: %s", e.BestRoute)
	}
	if len(e.Recent) != 5 {
		t.Fatal("последние рейсы — не больше 5")
	}
	if z := ComputeEarnings(nil, now, tz, 0); z.GoalPct != 0 || len(z.Days) != 7 || z.WeekChange != 0 {
		t.Fatal("пустой заработок без деления на ноль")
	}
	if over := ComputeEarnings(trips, now, tz, 1_000_000); over.GoalPct != 100 || over.GoalLeft != 0 {
		t.Fatal("перевыполненная цель — 100% и ноль осталось")
	}
}

func TestComputeFleetEarnings(t *testing.T) {
	now := time.Date(2026, 11, 18, 12, 0, 0, 0, tz)
	a, b, c := uuid.New(), uuid.New(), uuid.New()
	drivers := map[uuid.UUID]FleetDriverEarning{
		a: {DriverID: a.String(), Name: "Азиз"}, b: {DriverID: b.String(), Name: "Бобур"}, c: {DriverID: c.String(), Name: "Вали"},
	}
	trips := []entity.TripEarning{
		{DriverID: a, Amount: 6e6, CompletedAt: now.Add(-2 * time.Hour)},
		{DriverID: a, Amount: 2e6, CompletedAt: now.AddDate(0, 0, -10)},
		{DriverID: b, Amount: 2e6, CompletedAt: now.AddDate(0, 0, -5)},
		{DriverID: uuid.New(), Amount: 9e9, CompletedAt: now}, // чужой водитель — не считаем
	}
	fe := ComputeFleetEarnings(trips, drivers, now, tz)
	if fe.Month.Earned != 10e6 || fe.Month.Trips != 3 || fe.Week.Earned != 6e6 {
		t.Fatalf("итоги парка: %+v %+v", fe.Month, fe.Week)
	}
	if fe.Drivers[0].Name != "Азиз" || fe.Drivers[0].Share != 80 || fe.Drivers[0].IdleDays != 0 {
		t.Fatalf("лидер: %+v", fe.Drivers[0])
	}
	if fe.Idle != 2 { // Бобур 5 дней, Вали весь месяц
		t.Fatalf("простаивают: %d", fe.Idle)
	}
	if fe.Drivers[2].Name != "Вали" || fe.Drivers[2].LastTrip != "" {
		t.Fatal("без рейсов — последним и без даты")
	}
}

func TestFrequentRoutesAndReports(t *testing.T) {
	d := func(day int) time.Time { return time.Date(2026, 11, day, 10, 0, 0, 0, tz) }
	drv := uuid.New()
	rows := []entity.CustomerOrderRow{ // от новых к старым
		{OrderID: uuid.New(), Status: entity.OrderStatusSearching, FromCountry: "UZ", FromRegion: "Ташкент", ToCountry: "UZ", ToRegion: "Самарканд", VehicleType: "closed", WeightKg: 18000, TotalCost: 3.8e6, CreatedAt: d(17)},
		{OrderID: uuid.New(), Status: entity.OrderStatusCompleted, FromCountry: "UZ", FromRegion: "Ташкент", ToCountry: "UZ", ToRegion: "Самарканд", VehicleType: "closed", TotalCost: 3.6e6, DriverID: &drv, CreatedAt: d(10)},
		{OrderID: uuid.New(), Status: entity.OrderStatusCompleted, FromCountry: "UZ", FromRegion: "Бухара", ToCountry: "UZ", ToRegion: "Ташкент", VehicleType: "flatbed", TotalCost: 6e6, DriverID: &drv, CreatedAt: d(5)},
		{OrderID: uuid.New(), Status: entity.OrderStatusCancelled, FromCountry: "UZ", FromRegion: "Ташкент", ToCountry: "UZ", ToRegion: "Фергана", VehicleType: "labo", CreatedAt: d(3)},
		{OrderID: uuid.New(), Status: entity.OrderStatusCompleted, FromCountry: "UZ", FromRegion: "Ташкент", ToCountry: "UZ", ToRegion: "Самарканд", VehicleType: "closed", TotalCost: 3e6, CreatedAt: time.Date(2026, 10, 20, 9, 0, 0, 0, tz)},
	}
	fr := ComputeFrequentRoutes(rows, 5)
	if len(fr) != 2 || fr[0].Route != "Ташкент → Самарканд" || fr[0].Count != 3 || fr[0].WeightKg != 18000 {
		t.Fatalf("частые маршруты: %+v", fr)
	}
	start := time.Date(2026, 11, 1, 0, 0, 0, 0, tz)
	rep := ComputeCustomerReport(rows, start, start.AddDate(0, 1, 0))
	if rep.Orders != 4 || rep.Completed != 2 || rep.Cancelled != 1 || rep.Active != 1 {
		t.Fatalf("счётчики отчёта: %+v", rep)
	}
	if rep.Amount != 9.6e6 || rep.AvgTrip != 4.8e6 || rep.Drivers != 1 || rep.PrevOrders != 1 || rep.PrevAmount != 3e6 {
		t.Fatalf("суммы отчёта: %+v", rep)
	}
	if rep.TopRoutes[0].Route != "Ташкент → Самарканд" || rep.TopRoutes[0].Count != 2 {
		t.Fatalf("топ маршрутов: %+v", rep.TopRoutes)
	}
	dr := ComputeDriverReport([]entity.TripEarning{
		{FromCountry: "UZ", FromRegion: "Бухара", ToCountry: "UZ", ToRegion: "Ташкент", Amount: 5e6, CompletedAt: d(4)},
		{FromCountry: "UZ", FromRegion: "Бухара", ToCountry: "UZ", ToRegion: "Ташкент", Amount: 1e6, CompletedAt: time.Date(2026, 10, 30, 9, 0, 0, 0, tz)},
	}, start, start.AddDate(0, 1, 0))
	if dr.Amount != 5e6 || dr.Completed != 1 || dr.PrevAmount != 1e6 {
		t.Fatalf("отчёт водителя: %+v", dr)
	}
}

func TestDigestOncePerDay(t *testing.T) {
	r := newFake()
	n := &fakeNotifier{}
	s := svc(r, n)
	a, b, c := uuid.New(), uuid.New(), uuid.New()
	r.routes = []*entity.RouteSubscription{{UserID: a, FromRegion: "Ташкент", IsActive: true},
		{UserID: b, FromRegion: "Бухара", IsActive: true}, {UserID: c, FromRegion: "Навои", IsActive: true}}
	r.open[a], r.open[b], r.open[c] = 7, 0, 3
	r.digestOff[c] = true
	day := time.Date(2026, 11, 18, 8, 5, 0, 0, tz)
	if got := s.RunDigest(context.Background(), day); got != 1 {
		t.Fatalf("сводка: ждали 1 (у второго нет грузов, третий выключил), получили %d", got)
	}
	if !strings.Contains(n.msgs[0].body, "7 новых грузов") {
		t.Fatalf("текст сводки: %q", n.msgs[0].body)
	}
	if got := s.RunDigest(context.Background(), day.Add(30*time.Minute)); got != 0 {
		t.Fatal("в тот же день повторно не отправляем")
	}
	if got := s.RunDigest(context.Background(), day.AddDate(0, 0, 1)); got != 1 {
		t.Fatal("на следующий день — снова")
	}
}

func TestFavoritesOnlyAfterTrip(t *testing.T) {
	r := newFake()
	s := svc(r, nil)
	c, worked, stranger := uuid.New(), uuid.New(), uuid.New()
	r.worked[worked] = 2
	if err := s.AddFavorite(context.Background(), c, stranger); !errors.Is(err, ErrNotWorkedWith) {
		t.Fatal("незнакомого водителя в избранное нельзя")
	}
	if err := s.AddFavorite(context.Background(), c, worked); err != nil || !r.favs[worked] {
		t.Fatal("водителя после рейса — можно")
	}
}

func TestSuggestReturnLoadsText(t *testing.T) {
	r := newFake()
	n := &fakeNotifier{}
	s := svc(r, n)
	o := &entity.Order{ID: uuid.New(), FromCountry: "UZ", FromRegion: "Ташкент", ToCountry: "UZ", ToRegion: "Бухара"}
	r.searching = []*entity.Order{{ID: uuid.New(), FromRegion: "Бухара", ToRegion: "Ташкент"}, {ID: uuid.New(), FromRegion: "Навои", ToRegion: "Хорезм"}}
	if got := s.SuggestReturnLoads(context.Background(), uuid.New(), o, "accepted"); got != 2 {
		t.Fatalf("ждали 2, получили %d", got)
	}
	if !strings.Contains(n.msgs[0].body, "Бухара и рядом: 2 груза · 1 обратно домой (Ташкент)") || n.msgs[0].data["open"] != "return:"+o.ID.String() {
		t.Fatalf("уведомление: %+v", n.msgs[0])
	}
	r.searching = nil
	if got := s.SuggestReturnLoads(context.Background(), uuid.New(), o, "completed"); got != 0 || len(n.msgs) != 1 {
		t.Fatal("если грузов нет — молчим")
	}
}

func TestLabels(t *testing.T) {
	cases := map[int]string{1: "1 груз", 2: "2 груза", 5: "5 грузов", 11: "11 грузов", 21: "21 груз", 23: "23 груза", 112: "112 грузов"}
	for n, want := range cases {
		if got := plural(n, "груз", "груза", "грузов"); got != want {
			t.Fatalf("plural(%d)=%s", n, got)
		}
	}
	if Money(3859000) != "3 859 000 сум" || Money(0) != "0 сум" {
		t.Fatal(Money(3859000))
	}
	if Tons(3500) != "3,5" || Tons(20000) != "20" {
		t.Fatal(Tons(3500))
	}
	if Place("KZ", "Шымкент") != "Казахстан · Шымкент" || Place("UZ", "Бухара") != "Бухара" || Place("RU", "") != "Россия · все области" {
		t.Fatal("Place")
	}
}

func (f *fakeRepo) DriverTrust(_ context.Context, id uuid.UUID) (entity.DriverTrust, error) {
	return f.trust[id], nil
}
func (f *fakeRepo) CountOnlineNear(_ context.Context, _, _, _ float64, _ time.Duration) (int, error) {
	return f.online, nil
}
func (f *fakeRepo) MedianAcceptMinutes(_ context.Context, region string, _ time.Time) (float64, int, error) {
	v := f.medRegion[region]
	return v[0], int(v[1]), nil
}
func (f *fakeRepo) ListDocuments(_ context.Context, status string, _ int) ([]entity.AdminDocument, error) {
	var out []entity.AdminDocument
	for id, st := range f.docs {
		if status == "" || st == status {
			out = append(out, entity.AdminDocument{DriverDocument: entity.DriverDocument{ID: id, Status: st, DocType: "license"}})
		}
	}
	return out, nil
}
func (f *fakeRepo) SetDocumentStatus(_ context.Context, id uuid.UUID, status string) (uuid.UUID, string, error) {
	if _, ok := f.docs[id]; !ok {
		return uuid.Nil, "", domainerrors.ErrNotFound
	}
	f.docs[id] = status
	return f.docOwner, "license", nil
}
