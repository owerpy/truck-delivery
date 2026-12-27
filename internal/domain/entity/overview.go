package entity

import "time"

// Overview — сводка для первого экрана панели: итог с запуска, рост,
// города, цифры за период и то, что ждёт решения оператора.
type Overview struct {
	Totals      OverviewTotals    `json:"totals"`
	Period      OverviewPeriod    `json:"period"`
	Months      []OverviewMonth   `json:"months"`
	Cities      []OverviewCity    `json:"cities"`
	CitiesOther int64             `json:"cities_other"`
	Now         OverviewNow       `json:"now"`
	Attention   OverviewAttention `json:"attention"`
	Routes      []OverviewRoute   `json:"routes"`
	MapRegions  []OverviewCity    `json:"map_regions"` // заявки по областям Узбекистана, для карты
	MapRoutes   []OverviewRoute   `json:"map_routes"`  // самые частые маршруты внутри страны
	Feed        []OverviewEvent   `json:"feed"`
	Goals       OverviewGoals     `json:"goals"`
	Statuses    map[string]int64  `json:"statuses"`
}

type OverviewTotals struct {
	Users           int64   `json:"users"`
	Customers       int64   `json:"customers"`
	Drivers         int64   `json:"drivers"`
	FleetOwners     int64   `json:"fleet_owners"`
	Blocked         int64   `json:"blocked"`
	VerifiedDrivers int64   `json:"verified_drivers"`
	OrdersTotal     int64   `json:"orders_total"`
	OrdersCompleted int64   `json:"orders_completed"`
	TonsDelivered   float64 `json:"tons_delivered"`
	Cities          int64   `json:"cities"`
	Regions         int64   `json:"regions"` // области Узбекистана, где уже были завершённые рейсы (из 14)
}

// OverviewPeriod — цифры за последние Days дней и за такой же период до этого.
type OverviewPeriod struct {
	Days                int     `json:"days"`
	OrdersCreated       int64   `json:"orders_created"`
	OrdersCreatedPrev   int64   `json:"orders_created_prev"`
	OrdersCompleted     int64   `json:"orders_completed"`
	OrdersCompletedPrev int64   `json:"orders_completed_prev"`
	Turnover            float64 `json:"turnover"`
	TurnoverPrev        float64 `json:"turnover_prev"`
	ActiveUsers         int64   `json:"active_users"`
	ActiveUsersPrev     int64   `json:"active_users_prev"`
}

type OverviewMonth struct {
	Month     string `json:"month"` // ГГГГ-ММ, по Ташкенту
	Orders    int64  `json:"orders"`
	Completed int64  `json:"completed"`
}

type OverviewCity struct {
	Name   string `json:"name"`
	Orders int64  `json:"orders"`
}

type OverviewNow struct {
	Searching       int64 `json:"searching"`
	AwaitingConfirm int64 `json:"awaiting_confirm"`
	OnTheWay        int64 `json:"on_the_way"`
}

// OverviewAttention — то, что ждёт решения оператора, и как давно ждёт.
type OverviewAttention struct {
	StaleOrders        int64 `json:"stale_orders"` // ищут водителя дольше суток
	OldestStaleDays    int   `json:"oldest_stale_days"`
	QuietTrips         int64 `json:"quiet_trips"` // в пути, а изменений нет больше недели
	OldestQuietDays    int   `json:"oldest_quiet_days"`
	PendingDocs        int64 `json:"pending_docs"`
	OldestDocDays      int   `json:"oldest_doc_days"`
	OpenTickets        int64 `json:"open_tickets"`
	OldestTicketHours  int   `json:"oldest_ticket_hours"`
	DeletionRequests   int64 `json:"deletion_requests"`
	OldestDeletionDays int   `json:"oldest_deletion_days"`
}

type OverviewRoute struct {
	From      string  `json:"from"`
	To        string  `json:"to"`
	Orders    int64   `json:"orders"`
	Completed int64   `json:"completed"`
	AvgPrice  float64 `json:"avg_price"`
}

// AdminOrder — строка списка заявок в панели: заявка вместе с заказчиком,
// водителем и ценой. Раньше список отдавал только заявку, и в таблице
// вместо людей стояли прочерки.
type AdminOrder struct {
	ID               string           `json:"id"`
	OrderNumber      string           `json:"order_number"`
	Status           string           `json:"status"`
	ConfirmState     string           `json:"confirm_state"`
	FromRegion       string           `json:"from_region"`
	ToRegion         string           `json:"to_region"`
	FromCountry      string           `json:"from_country"`
	ToCountry        string           `json:"to_country"`
	CargoDescription string           `json:"cargo_description"`
	WeightKg         float64          `json:"weight_kg"`
	VehicleType      string           `json:"vehicle_type"`
	TotalCost        *float64         `json:"total_cost"`
	OfferedPrice     *float64         `json:"offered_price"`
	CreatedAt        time.Time        `json:"created_at"`
	ScheduledAt      *time.Time       `json:"scheduled_at"`
	CustomerID       string           `json:"customer_id"`
	AssignedDriverID *string          `json:"assigned_driver_id"`
	Customer         *AdminOrderParty `json:"customer"`
	Driver           *AdminOrderParty `json:"driver"`
}

type AdminOrderParty struct {
	ID       string `json:"id"`
	FullName string `json:"full_name"`
	Phone    string `json:"phone"`
}

// OverviewEvent — строка ленты событий. Kind: order_created, order_driver_picked,
// order_in_progress, order_completed, order_cancelled, user_driver,
// user_customer, user_fleet_owner, ticket.
type OverviewEvent struct {
	Kind        string    `json:"kind"`
	At          time.Time `json:"at"`
	OrderNumber string    `json:"order_number"`
	From        string    `json:"from"`
	To          string    `json:"to"`
	Name        string    `json:"name"`
	Text        string    `json:"text"`
}

// OverviewGoals — цели на текущий месяц и сколько уже сделано.
type OverviewGoals struct {
	Set           bool  `json:"set"`
	OrdersTarget  int64 `json:"orders_target"`
	TripsTarget   int64 `json:"trips_target"`
	DriversTarget int64 `json:"drivers_target"`
	OrdersFact    int64 `json:"orders_fact"`
	TripsFact     int64 `json:"trips_fact"`
	DriversFact   int64 `json:"drivers_fact"`
	DaysLeft      int   `json:"days_left"`
}

// AdminSearchUser — человек в результатах общего поиска и в его карточке.
type AdminSearchUser struct {
	ID         string     `json:"id"`
	FullName   string     `json:"full_name"`
	Phone      string     `json:"phone"`
	Role       string     `json:"role"`
	Region     string     `json:"region"`
	Status     string     `json:"status"`
	CreatedAt  time.Time  `json:"created_at"`
	LastSeenAt *time.Time `json:"last_seen_at"`
	Orders     int64      `json:"orders"`
}
