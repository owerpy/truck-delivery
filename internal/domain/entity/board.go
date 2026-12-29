package entity

import (
	"time"

	"github.com/google/uuid"
)

// BoardKind — тип объявления на доске.
const (
	BoardKindCargo = "cargo" // ищут машину под груз
	BoardKindTruck = "truck" // свободная машина ищет груз
	// BoardKindRepeat — старый повтор того же груза: водителю не показываем
	BoardKindRepeat = "repeat"
)

// BoardAd — объявление с доски (собрано userbot'ом из TG-канала и распознано ИИ).
type BoardAd struct {
	ID              uuid.UUID
	Kind            string
	FromRegion      string
	ToRegion        string
	FromCountry     string
	ToCountry       string
	CargoDesc       string
	WeightKg        *float64
	VehicleType     string
	PriceText       string
	DateText        string
	ContactPhone    string
	ContactUsername string
	Lang            string
	OriginalText    string
	SourceChannel   string
	SourceMsgID     *int64
	SourceLink      string
	PostedAt        *time.Time
	CreatedAt       time.Time
}

// BoardChannel — канал, который слушает userbot.
type BoardChannel struct {
	ID       uuid.UUID
	Channel  string
	Title    string
	IsActive bool
	AddedAt  time.Time
}

// BoardFilter — фильтры ленты доски объявлений.
type BoardFilter struct {
	Kind        string
	FromCountry string
	FromRegion  string
	ToCountry   string
	ToRegion    string
	VehicleType string
	Limit       int
	Offset      int
}
