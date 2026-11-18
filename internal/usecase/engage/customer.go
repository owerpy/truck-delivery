package engage

import (
	"context"
	"sort"
	"time"

	"github.com/google/uuid"
	"github.com/truck-delivery/platform/internal/domain/entity"
)

// ─── Постоянные водители заказчика ──────────────────────────────────────────

type FavoriteDriverInfo struct {
	DriverID      string  `json:"driver_id"`
	Name          string  `json:"name"`
	Phone         string  `json:"phone"`
	Plate         string  `json:"plate"`
	Model         string  `json:"model"`
	VehicleType   string  `json:"vehicle_type"`
	Rating        float64 `json:"rating"`
	TripsTogether int     `json:"trips_together"`
	IsFavorite    bool    `json:"is_favorite"`
	Verified      bool    `json:"verified"`   // права проверены
	TripsDone     int     `json:"trips_done"` // всего выполненных перевозок
}

// FavoriteDrivers — избранные водители и (отдельным списком) те, с кем уже ездили,
// чтобы заказчик мог добавить их в избранное одним касанием.
func (s *Service) FavoriteDrivers(ctx context.Context, customerID uuid.UUID) (favorites, recent []FavoriteDriverInfo, err error) {
	favs, err := s.repo.ListFavorites(ctx, customerID)
	if err != nil {
		return nil, nil, err
	}
	worked, err := s.repo.DriversWorkedWith(ctx, customerID)
	if err != nil {
		return nil, nil, err
	}
	isFav := map[uuid.UUID]bool{}
	ids := []uuid.UUID{}
	for _, f := range favs {
		isFav[f.DriverID] = true
		ids = append(ids, f.DriverID)
	}
	for id := range worked {
		if !isFav[id] {
			ids = append(ids, id)
		}
	}
	info := s.driverInfo(ctx, ids)
	for _, f := range favs {
		d := info[f.DriverID]
		d.DriverID = f.DriverID.String()
		if d.Name == "" {
			d.Name, d.Phone = f.FullName, f.Phone
		}
		d.TripsTogether = worked[f.DriverID]
		d.IsFavorite = true
		favorites = append(favorites, d)
	}
	for id, n := range worked {
		if isFav[id] {
			continue
		}
		d := info[id]
		d.DriverID = id.String()
		d.TripsTogether = n
		recent = append(recent, d)
	}
	sort.SliceStable(recent, func(i, j int) bool {
		if recent[i].TripsTogether != recent[j].TripsTogether {
			return recent[i].TripsTogether > recent[j].TripsTogether
		}
		return recent[i].Name < recent[j].Name
	})
	return favorites, recent, nil
}

func (s *Service) driverInfo(ctx context.Context, ids []uuid.UUID) map[uuid.UUID]FavoriteDriverInfo {
	out := map[uuid.UUID]FavoriteDriverInfo{}
	if len(ids) == 0 || s.drivers == nil {
		return out
	}
	profiles, err := s.drivers.GetByIDs(ctx, ids)
	if err != nil {
		return out
	}
	var vs map[uuid.UUID][]*entity.Vehicle
	if s.vehicles != nil {
		vs, _ = s.vehicles.GetByDriverIDs(ctx, ids)
	}
	for id, p := range profiles {
		d := FavoriteDriverInfo{DriverID: id.String()}
		if s.users != nil {
			if u, uerr := s.users.GetByID(ctx, p.UserID); uerr == nil && u != nil {
				d.Name, d.Phone = u.FullName, u.Phone
			}
		}
		if list := vs[id]; len(list) > 0 {
			d.Plate, d.Model, d.VehicleType = list[0].PlateNumber, list[0].Model, string(list[0].Type)
		}
		if s.ratings != nil {
			if sum, rerr := s.ratings.GetSummaryByDriverID(ctx, id); rerr == nil && sum != nil {
				d.Rating = sum.Average
			}
		}
		t := s.DriverTrust(ctx, id)
		d.Verified, d.TripsDone = t.Verified, t.Trips
		out[id] = d
	}
	return out
}

func (s *Service) AddFavorite(ctx context.Context, customerID, driverID uuid.UUID) error {
	worked, err := s.repo.DriversWorkedWith(ctx, customerID)
	if err != nil {
		return err
	}
	if worked[driverID] == 0 {
		return ErrNotWorkedWith
	}
	return s.repo.AddFavorite(ctx, customerID, driverID)
}

func (s *Service) RemoveFavorite(ctx context.Context, customerID, driverID uuid.UUID) error {
	return s.repo.RemoveFavorite(ctx, customerID, driverID)
}

// ─── Частые маршруты: повтор заявки в одно касание ──────────────────────────

type FrequentRoute struct {
	FromCountry string  `json:"from_country"`
	FromRegion  string  `json:"from_region"`
	ToCountry   string  `json:"to_country"`
	ToRegion    string  `json:"to_region"`
	VehicleType string  `json:"vehicle_type"`
	Route       string  `json:"route"`
	Count       int     `json:"count"`
	LastOrderID string  `json:"last_order_id"`
	LastPrice   float64 `json:"last_price"`
	WeightKg    float64 `json:"weight_kg"`
	VolumeM3    float64 `json:"volume_m3"`
	CargoDesc   string  `json:"cargo_desc"`
	LastAt      string  `json:"last_at"`
}

// ComputeFrequentRoutes — чистая функция (покрыта тестами). rows — от новых к старым.
func ComputeFrequentRoutes(rows []entity.CustomerOrderRow, limit int) []FrequentRoute {
	idx := map[string]int{}
	var out []FrequentRoute
	last := map[string]time.Time{}
	for _, r := range rows {
		if r.Status == entity.OrderStatusCancelled {
			continue
		}
		key := r.FromCountry + "|" + r.FromRegion + "|" + r.ToCountry + "|" + r.ToRegion + "|" + r.VehicleType
		if i, ok := idx[key]; ok {
			out[i].Count++
			continue
		}
		idx[key] = len(out)
		last[key] = r.CreatedAt
		out = append(out, FrequentRoute{
			FromCountry: r.FromCountry, FromRegion: r.FromRegion, ToCountry: r.ToCountry, ToRegion: r.ToRegion,
			VehicleType: r.VehicleType, Route: Place(r.FromCountry, r.FromRegion) + " → " + Place(r.ToCountry, r.ToRegion),
			Count: 1, LastOrderID: r.OrderID.String(), LastPrice: r.TotalCost, WeightKg: r.WeightKg, VolumeM3: r.VolumeM3,
			CargoDesc: r.CargoDesc, LastAt: r.CreatedAt.Format(time.RFC3339),
		})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Count > out[j].Count })
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out
}

func (s *Service) FrequentRoutes(ctx context.Context, customerID uuid.UUID) ([]FrequentRoute, error) {
	rows, err := s.repo.CustomerOrders(ctx, customerID, s.now().AddDate(0, 0, -frequentDays))
	if err != nil {
		return nil, err
	}
	return ComputeFrequentRoutes(rows, 5), nil
}

// ─── Отчёт за месяц ─────────────────────────────────────────────────────────

type RouteCount struct {
	Route string  `json:"route"`
	Count int     `json:"count"`
	Sum   float64 `json:"sum"`
}

type MonthReport struct {
	Month      string       `json:"month"` // YYYY-MM
	Role       string       `json:"role"`
	Orders     int          `json:"orders"`
	Completed  int          `json:"completed"`
	Cancelled  int          `json:"cancelled"`
	Active     int          `json:"active"`
	Amount     float64      `json:"amount"` // заказчик: потрачено; водитель: заработано
	AvgTrip    float64      `json:"avg_trip"`
	Drivers    int          `json:"drivers"`
	TopRoutes  []RouteCount `json:"top_routes"`
	PrevAmount float64      `json:"prev_amount"`
	PrevOrders int          `json:"prev_orders"`
}

func monthBounds(month string, now time.Time, loc *time.Location) (time.Time, time.Time, error) {
	if month == "" {
		n := now.In(loc)
		start := time.Date(n.Year(), n.Month(), 1, 0, 0, 0, 0, loc)
		return start, start.AddDate(0, 1, 0), nil
	}
	t, err := time.ParseInLocation("2006-01", month, loc)
	if err != nil {
		return time.Time{}, time.Time{}, err
	}
	return t, t.AddDate(0, 1, 0), nil
}

// ComputeCustomerReport — чистая функция (покрыта тестами).
func ComputeCustomerReport(rows []entity.CustomerOrderRow, start, end time.Time) MonthReport {
	r := MonthReport{Month: start.Format("2006-01"), Role: "customer"}
	prevStart := start.AddDate(0, -1, 0)
	routes := map[string]*RouteCount{}
	drivers := map[uuid.UUID]bool{}
	for _, o := range rows {
		at := o.CreatedAt.In(start.Location())
		if !at.Before(prevStart) && at.Before(start) {
			r.PrevOrders++
			if o.Status == entity.OrderStatusCompleted {
				r.PrevAmount += o.TotalCost
			}
			continue
		}
		if at.Before(start) || !at.Before(end) {
			continue
		}
		r.Orders++
		switch o.Status {
		case entity.OrderStatusCompleted:
			r.Completed++
			r.Amount += o.TotalCost
			if o.DriverID != nil {
				drivers[*o.DriverID] = true
			}
		case entity.OrderStatusCancelled:
			r.Cancelled++
		default:
			r.Active++
		}
		if o.Status != entity.OrderStatusCancelled {
			key := Place(o.FromCountry, o.FromRegion) + " → " + Place(o.ToCountry, o.ToRegion)
			if routes[key] == nil {
				routes[key] = &RouteCount{Route: key}
			}
			routes[key].Count++
			routes[key].Sum += o.TotalCost
		}
	}
	r.Drivers = len(drivers)
	if r.Completed > 0 {
		r.AvgTrip = r.Amount / float64(r.Completed)
	}
	r.TopRoutes = topRoutes(routes)
	return r
}

// ComputeDriverReport — заработок водителя за месяц.
func ComputeDriverReport(trips []entity.TripEarning, start, end time.Time) MonthReport {
	r := MonthReport{Month: start.Format("2006-01"), Role: "driver"}
	prevStart := start.AddDate(0, -1, 0)
	routes := map[string]*RouteCount{}
	for _, t := range trips {
		at := t.CompletedAt.In(start.Location())
		if !at.Before(prevStart) && at.Before(start) {
			r.PrevOrders++
			r.PrevAmount += t.Amount
			continue
		}
		if at.Before(start) || !at.Before(end) {
			continue
		}
		r.Orders++
		r.Completed++
		r.Amount += t.Amount
		key := Place(t.FromCountry, t.FromRegion) + " → " + Place(t.ToCountry, t.ToRegion)
		if routes[key] == nil {
			routes[key] = &RouteCount{Route: key}
		}
		routes[key].Count++
		routes[key].Sum += t.Amount
	}
	if r.Completed > 0 {
		r.AvgTrip = r.Amount / float64(r.Completed)
	}
	r.TopRoutes = topRoutes(routes)
	return r
}

func topRoutes(m map[string]*RouteCount) []RouteCount {
	out := []RouteCount{}
	for _, v := range m {
		out = append(out, *v)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		if out[i].Sum != out[j].Sum {
			return out[i].Sum > out[j].Sum
		}
		return out[i].Route < out[j].Route
	})
	if len(out) > 3 {
		out = out[:3]
	}
	return out
}

// MonthlyReport — отчёт за месяц для заказчика или водителя.
func (s *Service) MonthlyReport(ctx context.Context, userID uuid.UUID, role entity.Role, month string) (*MonthReport, error) {
	start, end, err := monthBounds(month, s.now(), s.loc)
	if err != nil {
		return nil, err
	}
	prev := start.AddDate(0, -1, 0)
	switch role {
	case entity.RoleDriver:
		p, err := s.drivers.GetByUserID(ctx, userID)
		if err != nil {
			return nil, err
		}
		trips, err := s.repo.CompletedTrips(ctx, []uuid.UUID{p.ID}, prev)
		if err != nil {
			return nil, err
		}
		r := ComputeDriverReport(trips, start, end)
		return &r, nil
	default:
		rows, err := s.repo.CustomerOrders(ctx, userID, prev)
		if err != nil {
			return nil, err
		}
		r := ComputeCustomerReport(rows, start, end)
		return &r, nil
	}
}
