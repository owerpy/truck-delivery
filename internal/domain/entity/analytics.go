package entity

// AnalyticsDay — показатели одного дня (по Ташкенту).
type AnalyticsDay struct {
	Date            string `json:"date"`
	DAU             int    `json:"dau"`
	DAUDrivers      int    `json:"dau_drivers"`
	DAUCustomers    int    `json:"dau_customers"`
	OrdersCreated   int    `json:"orders_created"`
	OrdersAccepted  int    `json:"orders_accepted"`
	OrdersCompleted int    `json:"orders_completed"`
	Registrations   int    `json:"registrations"`
}

// FunnelStep — шаг воронки: сколько людей дошло.
type FunnelStep struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Count int    `json:"count"`
}

// AcceptBucket — сколько заявок приняли за такое время.
type AcceptBucket struct {
	Label string `json:"label"`
	Count int    `json:"count"`
}

// Analytics — продуктовые метрики для админки.
type Analytics struct {
	Days    []AnalyticsDay `json:"days"`
	Summary struct {
		DAUToday         int     `json:"dau_today"`
		WAU              int     `json:"wau"`
		MAU              int     `json:"mau"`
		Stickiness       float64 `json:"stickiness"`          // средний DAU за 7 дней / MAU, %
		OrdersPerDay7    float64 `json:"orders_per_day_7"`    // заявок в день, среднее за 7 дней
		MedianAcceptMin7 float64 `json:"median_accept_min_7"` // медиана минут до отклика, 7 дней
		MedianAccept30   float64 `json:"median_accept_min_30"`
		AcceptRate30     float64 `json:"accept_rate_30"`   // % заявок за 30 дней, которые кто-то принял
		CompleteRate30   float64 `json:"complete_rate_30"` // % заявок за 30 дней, доведённых до конца
		Orders30         int     `json:"orders_30"`
		Retention7       float64 `json:"retention_7"` // % зарегистрированных 8–14 дней назад, кто заходил в последние 7 дней
	} `json:"summary"`
	DriverFunnel   []FunnelStep   `json:"driver_funnel"`
	CustomerFunnel []FunnelStep   `json:"customer_funnel"`
	AcceptTime     []AcceptBucket `json:"accept_time"`
}
