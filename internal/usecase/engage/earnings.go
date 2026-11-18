package engage

import (
	"context"
	"sort"
	"time"

	"github.com/google/uuid"
	"github.com/truck-delivery/platform/internal/domain/entity"
)

// ─── Заработок водителя и цель недели ───────────────────────────────────────

type DayEarning struct {
	Date   string  `json:"date"` // YYYY-MM-DD по Ташкенту
	Label  string  `json:"label"`
	Earned float64 `json:"earned"`
	Trips  int     `json:"trips"`
}

type Period struct {
	Earned float64 `json:"earned"`
	Trips  int     `json:"trips"`
}

type TripLine struct {
	OrderID     string  `json:"order_id"`
	Route       string  `json:"route"`
	Amount      float64 `json:"amount"`
	CompletedAt string  `json:"completed_at"`
}

type Earnings struct {
	Week       Period       `json:"week"`
	PrevWeek   Period       `json:"prev_week"`
	Month      Period       `json:"month"`
	Days       []DayEarning `json:"days"` // текущая неделя пн…вс
	Goal       float64      `json:"weekly_goal"`
	GoalPct    int          `json:"goal_pct"`
	GoalLeft   float64      `json:"goal_left"`
	TripsToGo  int          `json:"trips_to_goal"` // сколько рейсов «средней цены» до цели
	AvgTrip    float64      `json:"avg_trip"`
	BestRoute  string       `json:"best_route"`
	Recent     []TripLine   `json:"recent"`
	WeekChange int          `json:"week_change_pct"` // к той же части прошлой недели
}

var weekdays = []string{"Пн", "Вт", "Ср", "Чт", "Пт", "Сб", "Вс"}

// startOfWeek — понедельник 00:00 по местному времени.
func startOfWeek(t time.Time) time.Time {
	d := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
	off := (int(d.Weekday()) + 6) % 7
	return d.AddDate(0, 0, -off)
}

// ComputeEarnings — чистая функция подсчёта (покрыта тестами).
func ComputeEarnings(trips []entity.TripEarning, now time.Time, loc *time.Location, goal float64) Earnings {
	now = now.In(loc)
	week := startOfWeek(now)
	prev := week.AddDate(0, 0, -7)
	prevSameMoment := now.AddDate(0, 0, -7)
	month := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, loc)
	e := Earnings{Goal: goal, Days: make([]DayEarning, 7)}
	for i := 0; i < 7; i++ {
		d := week.AddDate(0, 0, i)
		e.Days[i] = DayEarning{Date: d.Format("2006-01-02"), Label: weekdays[i]}
	}
	routeSum := map[string]float64{}
	var prevPartial float64
	for _, t := range trips {
		at := t.CompletedAt.In(loc)
		route := Place(t.FromCountry, t.FromRegion) + " → " + Place(t.ToCountry, t.ToRegion)
		switch {
		case !at.Before(week):
			e.Week.Earned += t.Amount
			e.Week.Trips++
			idx := int(at.Sub(week).Hours() / 24)
			if idx >= 0 && idx < 7 {
				e.Days[idx].Earned += t.Amount
				e.Days[idx].Trips++
			}
		case !at.Before(prev):
			e.PrevWeek.Earned += t.Amount
			e.PrevWeek.Trips++
			if !at.After(prevSameMoment) {
				prevPartial += t.Amount
			}
		}
		if !at.Before(month) {
			e.Month.Earned += t.Amount
			e.Month.Trips++
			routeSum[route] += t.Amount
		}
		if len(e.Recent) < 5 {
			e.Recent = append(e.Recent, TripLine{OrderID: t.OrderID.String(), Route: route, Amount: t.Amount,
				CompletedAt: at.Format(time.RFC3339)})
		}
	}
	if e.Month.Trips > 0 {
		e.AvgTrip = e.Month.Earned / float64(e.Month.Trips)
	}
	best := 0.0
	for r, v := range routeSum {
		if v > best || (v == best && r < e.BestRoute) {
			best, e.BestRoute = v, r
		}
	}
	if goal > 0 {
		pct := int(e.Week.Earned / goal * 100)
		if pct > 100 {
			pct = 100
		}
		e.GoalPct = pct
		if left := goal - e.Week.Earned; left > 0 {
			e.GoalLeft = left
			if e.AvgTrip > 0 {
				e.TripsToGo = int((left + e.AvgTrip - 1) / e.AvgTrip)
			}
		}
	}
	if prevPartial > 0 {
		e.WeekChange = int((e.Week.Earned - prevPartial) / prevPartial * 100)
	}
	return e
}

func (s *Service) since(now time.Time) time.Time {
	now = now.In(s.loc)
	m := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, s.loc)
	w := startOfWeek(now).AddDate(0, 0, -7)
	if w.Before(m) {
		return w
	}
	return m
}

func (s *Service) DriverEarnings(ctx context.Context, userID uuid.UUID) (*Earnings, error) {
	p, err := s.drivers.GetByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}
	now := s.now()
	trips, err := s.repo.CompletedTrips(ctx, []uuid.UUID{p.ID}, s.since(now))
	if err != nil {
		return nil, err
	}
	eng, err := s.repo.GetEngagement(ctx, userID)
	if err != nil {
		return nil, err
	}
	e := ComputeEarnings(trips, now, s.loc, eng.WeeklyGoalUZS)
	return &e, nil
}

func (s *Service) SetWeeklyGoal(ctx context.Context, userID uuid.UUID, goal float64) error {
	if goal < 0 || goal > 1e9 {
		return ErrBadGoal
	}
	return s.repo.SetWeeklyGoal(ctx, userID, goal)
}

func (s *Service) SetDigest(ctx context.Context, userID uuid.UUID, on bool) error {
	return s.repo.SetDigestEnabled(ctx, userID, on)
}

// SetBoardAlerts — уведомления о грузах с доски по маршрутам вкл/выкл.
func (s *Service) SetBoardAlerts(ctx context.Context, userID uuid.UUID, on bool) error {
	return s.repo.SetBoardAlerts(ctx, userID, on)
}

func (s *Service) GetEngagement(ctx context.Context, userID uuid.UUID) (*entity.Engagement, error) {
	return s.repo.GetEngagement(ctx, userID)
}

// ─── Выручка автопарка по водителям и простой ───────────────────────────────

type FleetDriverEarning struct {
	DriverID string  `json:"driver_id"`
	Name     string  `json:"name"`
	Plate    string  `json:"plate"`
	Month    Period  `json:"month"`
	Week     Period  `json:"week"`
	LastTrip string  `json:"last_trip_at,omitempty"`
	IdleDays int     `json:"idle_days"` // дней без завершённого рейса
	Share    int     `json:"share_pct"` // доля в выручке парка за месяц
	AvgTrip  float64 `json:"avg_trip"`
}

type FleetEarnings struct {
	Month   Period               `json:"month"`
	Week    Period               `json:"week"`
	Drivers []FleetDriverEarning `json:"drivers"`
	Idle    int                  `json:"idle_drivers"` // простаивают 3 дня и больше
}

// ComputeFleetEarnings — чистая функция (покрыта тестами).
func ComputeFleetEarnings(trips []entity.TripEarning, drivers map[uuid.UUID]FleetDriverEarning, now time.Time, loc *time.Location) FleetEarnings {
	now = now.In(loc)
	week := startOfWeek(now)
	month := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, loc)
	last := map[uuid.UUID]time.Time{}
	for _, t := range trips {
		d, ok := drivers[t.DriverID]
		if !ok {
			continue
		}
		at := t.CompletedAt.In(loc)
		if !at.Before(month) {
			d.Month.Earned += t.Amount
			d.Month.Trips++
		}
		if !at.Before(week) {
			d.Week.Earned += t.Amount
			d.Week.Trips++
		}
		if at.After(last[t.DriverID]) {
			last[t.DriverID] = at
		}
		drivers[t.DriverID] = d
	}
	var out FleetEarnings
	for id, d := range drivers {
		if l, ok := last[id]; ok {
			d.LastTrip = l.Format(time.RFC3339)
			d.IdleDays = int(now.Sub(l).Hours() / 24)
		} else {
			d.IdleDays = int(now.Sub(month).Hours()/24) + 1
		}
		if d.Month.Trips > 0 {
			d.AvgTrip = d.Month.Earned / float64(d.Month.Trips)
		}
		if d.IdleDays >= 3 {
			out.Idle++
		}
		out.Month.Earned += d.Month.Earned
		out.Month.Trips += d.Month.Trips
		out.Week.Earned += d.Week.Earned
		out.Week.Trips += d.Week.Trips
		out.Drivers = append(out.Drivers, d)
	}
	for i := range out.Drivers {
		if out.Month.Earned > 0 {
			out.Drivers[i].Share = int(out.Drivers[i].Month.Earned / out.Month.Earned * 100)
		}
	}
	sort.SliceStable(out.Drivers, func(i, j int) bool {
		if out.Drivers[i].Month.Earned != out.Drivers[j].Month.Earned {
			return out.Drivers[i].Month.Earned > out.Drivers[j].Month.Earned
		}
		return out.Drivers[i].Name < out.Drivers[j].Name
	})
	return out
}

func (s *Service) FleetEarnings(ctx context.Context, ownerID uuid.UUID) (*FleetEarnings, error) {
	fleet, err := s.fleets.GetByOwnerID(ctx, ownerID)
	if err != nil {
		return nil, err
	}
	profiles, err := s.fleets.GetDrivers(ctx, fleet.ID)
	if err != nil {
		return nil, err
	}
	ids := make([]uuid.UUID, 0, len(profiles))
	drivers := map[uuid.UUID]FleetDriverEarning{}
	for _, p := range profiles {
		ids = append(ids, p.ID)
		d := FleetDriverEarning{DriverID: p.ID.String()}
		if u, uerr := s.users.GetByID(ctx, p.UserID); uerr == nil && u != nil {
			d.Name = u.FullName
		}
		drivers[p.ID] = d
	}
	if s.vehicles != nil && len(ids) > 0 {
		if vs, verr := s.vehicles.GetByDriverIDs(ctx, ids); verr == nil {
			for id, list := range vs {
				if d, ok := drivers[id]; ok && len(list) > 0 {
					d.Plate = list[0].PlateNumber
					drivers[id] = d
				}
			}
		}
	}
	now := s.now()
	trips, err := s.repo.CompletedTrips(ctx, ids, s.since(now))
	if err != nil {
		return nil, err
	}
	fe := ComputeFleetEarnings(trips, drivers, now, s.loc)
	return &fe, nil
}
