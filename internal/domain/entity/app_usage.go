package entity

import "time"

// Visit — откуда человек зашёл: мини-апп или приложение и какая его версия.
// Version пуст — версия не известна.
type Visit struct {
	Source   string // app, tma или пусто
	Platform string // android, ios
	Version  string
	Build    int
}

// AppUsageRow — сколько людей на одной версии приложения.
type AppUsageRow struct {
	Platform string     `json:"platform"`
	Version  string     `json:"version"` // пусто — версия не известна
	Build    int        `json:"build_number"`
	People   int        `json:"people"`
	Drivers  int        `json:"drivers"`
	LastSeen *time.Time `json:"last_seen_at"`
}

// AppUsage — кто чем пользовался за последние Days дней.
type AppUsage struct {
	Days    int           `json:"days"`
	People  int           `json:"people"`   // в приложении
	TMAOnly int           `json:"tma_only"` // только в мини-аппе
	Rows    []AppUsageRow `json:"rows"`
}
