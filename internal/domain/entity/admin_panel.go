package entity

import (
	"errors"
	"time"
)

// Ошибки раздела «Команда и доступ».
var (
	ErrLastOwner    = errors.New("нельзя оставить панель без владельца")
	ErrBadPhone     = errors.New("номер должен быть в виде +998 и девять цифр")
	ErrStaffEnabled = errors.New("личные доступы уже включены")
)

// AdminPerson — строка раздела «Пользователи» в панели.
type AdminPerson struct {
	ID             string     `json:"id"`
	FullName       string     `json:"full_name"`
	Phone          string     `json:"phone"`
	CompanyName    string     `json:"company_name"`
	Role           string     `json:"role"`
	UserType       string     `json:"user_type"`
	Region         string     `json:"region"`
	Status         string     `json:"status"`
	CreatedAt      time.Time  `json:"created_at"`
	LastSeenAt     *time.Time `json:"last_seen_at"`
	LastSeenSource string     `json:"last_seen_source"`
	AppVersion     string     `json:"app_version"` // пусто — не известна
	TGLinked       bool       `json:"tg_linked"`   // делился номером с ботом или входил из мини-аппа
	TGUsername     string     `json:"tg_username"`
	VehicleModel   string     `json:"vehicle_model"`
	PlateNumber    string     `json:"plate_number"`
	VehicleType    string     `json:"vehicle_type"`
	CapacityKg     float64    `json:"capacity_kg"`
	Docs           string     `json:"docs"` // verified | pending | rejected | none
	Trips          int64      `json:"trips"`
	Rating         *float64   `json:"rating"`
	Ratings        int64      `json:"ratings"`
}

// AdminPeopleFilter — фильтры раздела «Пользователи». Пустое поле — фильтр не задан.
type AdminPeopleFilter struct {
	Role, Status, Docs, Region, Seen, Reg, Body, Tons, Trips, Rating, Kind, Sort, Q string
}

type AdminPersonOrder struct {
	ID           string    `json:"id"`
	OrderNumber  string    `json:"order_number"`
	FromRegion   string    `json:"from_region"`
	ToRegion     string    `json:"to_region"`
	Status       string    `json:"status"`
	ConfirmState string    `json:"confirm_state"`
	CreatedAt    time.Time `json:"created_at"`
}

// AdminPersonDetail — карточка человека: строка списка плюс его последние заявки.
type AdminPersonDetail struct {
	AdminPerson
	Orders []AdminPersonOrder `json:"orders"`
	Calls  []AdminCall        `json:"calls"` // и кому звонил он, и кто звонил ему
}

type AdminOrderStep struct {
	From string    `json:"from"`
	To   string    `json:"to"`
	At   time.Time `json:"at"`
}

// AdminOrderDetail — карточка заявки: строка списка, адреса и ход заявки.
type AdminOrderDetail struct {
	AdminOrder
	LoadAddress   string           `json:"load_address"`
	UnloadAddress string           `json:"unload_address"`
	VolumeM3      float64          `json:"volume_m3"`
	DeliveryType  string           `json:"delivery_type"`
	UpdatedAt     time.Time        `json:"updated_at"`
	History       []AdminOrderStep `json:"history"`
	Calls         []AdminCall      `json:"calls"`
}

// AuditEntry — запись журнала действий.
type AuditEntry struct {
	ID          int64          `json:"id"`
	At          time.Time      `json:"at"`
	ActorID     string         `json:"actor_id"`
	ActorName   string         `json:"actor_name"`
	ActorPhone  string         `json:"actor_phone"`
	Action      string         `json:"action"`
	TargetID    string         `json:"target_id"`
	TargetLabel string         `json:"target_label"`
	Details     map[string]any `json:"details"`
}

// SystemFacts — то, что о состоянии системы знает база.
type SystemFacts struct {
	DBLatencyMs    int64      `json:"db_latency_ms"`
	DBSize         string     `json:"db_size"`
	Migration      int64      `json:"migration"`
	SMSToday       int64      `json:"sms_today"`
	TelegramToday  int64      `json:"telegram_today"`
	LastCodeAt     *time.Time `json:"last_code_at"`
	TelegramLinked int64      `json:"telegram_linked"`
	BoardChannels  int64      `json:"board_channels"`
	BoardAds24h    int64      `json:"board_ads_24h"`
	BoardLastAdAt  *time.Time `json:"board_last_ad_at"`
	PushDevices    int64      `json:"push_devices"`
	DriversOnline  int64      `json:"drivers_online"`
	LastGeoAt      *time.Time `json:"last_geo_at"`
	AndroidVersion string     `json:"android_version"`
	IOSVersion     string     `json:"ios_version"`
	StaleDays      int        `json:"stale_days"`
}

// StaffMember — сотрудник панели. StaffRole пуст, пока личные доступы не включены.
type StaffMember struct {
	ID         string     `json:"id"`
	FullName   string     `json:"full_name"`
	Phone      string     `json:"phone"`
	Status     string     `json:"status"`
	StaffRole  string     `json:"staff_role"`
	CreatedAt  time.Time  `json:"created_at"`
	LastSeenAt *time.Time `json:"last_seen_at"`
	// HasPassword — задан ли личный пароль. Сам хеш наружу не отдаём.
	HasPassword bool `json:"has_password"`
}
