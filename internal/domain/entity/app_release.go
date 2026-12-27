package entity

import (
	"time"

	"github.com/google/uuid"
)

// AppRelease — выпущенная версия приложения.
// Сборка из магазина ведёт пользователя в Play/App Store (обновляться самой
// ей правила магазинов запрещают), сборка прямой раздачи качает файл сама.
type AppRelease struct {
	ID          uuid.UUID
	Platform    string // android | ios
	Version     string
	BuildNumber int
	MinVersion  string
	StoreURL    string
	FileURL     string
	Notes       string
	NotesUz     string
	IsPublished bool
	CreatedAt   time.Time
}
