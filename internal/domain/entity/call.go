package entity

import "time"

// AdminCallParty — участник звонка. ID пуст, если человека нет среди пользователей
// (например, автор объявления из Telegram).
type AdminCallParty struct {
	ID       string `json:"id"`
	FullName string `json:"full_name"`
	Phone    string `json:"phone"`
	Role     string `json:"role"`
}

// AdminCall — нажатие "Позвонить".
type AdminCall struct {
	ID          int64          `json:"id"`
	At          time.Time      `json:"at"`
	Caller      AdminCallParty `json:"caller"`
	Target      AdminCallParty `json:"target"`
	OrderID     string         `json:"order_id"`
	OrderNumber string         `json:"order_number"`
	FromRegion  string         `json:"from_region"`
	ToRegion    string         `json:"to_region"`
	Cargo       string         `json:"cargo"`
	Channel     string         `json:"channel"`
	Link        string         `json:"link"`
	Client      string         `json:"client"`
}

// AdminCallCounts — сколько звонили; считается по всем, а не по фильтру.
type AdminCallCounts struct {
	All   int64 `json:"all"`
	Today int64 `json:"today"`
	Week  int64 `json:"week"`
}
