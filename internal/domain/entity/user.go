package entity

import (
	"crypto/rand"
	"fmt"
	"time"

	"github.com/google/uuid"
)

type Role string

const (
	RoleCustomer   Role = "customer"
	RoleDriver     Role = "driver"
	RoleFleetOwner Role = "fleet_owner"
	RoleAdmin      Role = "admin"
	RoleDispatcher Role = "dispatcher"
)

type UserType string

const (
	UserTypeIndividual UserType = "individual"
	UserTypeLegal      UserType = "legal"
)

type UserStatus string

const (
	UserStatusPending UserStatus = "pending"
	UserStatusActive  UserStatus = "active"
	UserStatusBlocked UserStatus = "blocked"
)

type User struct {
	ID          uuid.UUID
	Phone       string
	FullName    string
	CompanyName *string
	Role        Role
	UserType    UserType
	Region      string
	Status      UserStatus
	IsVerified  bool
	InviteCode  string
	FCMToken    string
	CreatedAt   time.Time
	UpdatedAt   time.Time
	// Последняя активность: обновляется при обращениях к API, чтобы в админке
	// было видно, пользуется человек приложением или аккаунт заброшен.
	LastSeenAt *time.Time
	// Откуда заходил последний раз: "tma" (мини-апп) или "app" (приложение).
	LastSeenSource string
}

func NewUser(phone, fullName string, role Role, userType UserType, region string) *User {
	now := time.Now()
	return &User{
		ID:         uuid.New(),
		Phone:      phone,
		InviteCode: GenerateInviteCode(),
		FullName:   fullName,
		Role:       role,
		UserType:   userType,
		Region:     region,
		Status:     UserStatusPending,
		IsVerified: false,
		CreatedAt:  now,
		UpdatedAt:  now,
	}
}

func (u *User) IsActive() bool {
	return u.Status == UserStatusActive && u.IsVerified
}

func (u *User) Block() {
	u.Status = UserStatusBlocked
	u.UpdatedAt = time.Now()
}

func (u *User) Activate() {
	u.Status = UserStatusActive
	u.IsVerified = true
	u.UpdatedAt = time.Now()
}

func GenerateInviteCode() string {
	b := make([]byte, 3)
	_, _ = rand.Read(b)
	return fmt.Sprintf("%06X", b)
}

// DeletionRequest — заявка на удаление аккаунта, поданная с сайта
// (человеком, у которого приложение уже удалено).
type DeletionRequest struct {
	ID          uuid.UUID
	Phone       string
	Note        string
	Status      string // new | done | rejected
	CreatedAt   time.Time
	ProcessedAt *time.Time
	// Живые аккаунты с тем же номером: админу надо понимать, кого удалять.
	Matches []DeletionMatch
}

// DeletionMatch — аккаунт, найденный по номеру из заявки.
type DeletionMatch struct {
	UserID   uuid.UUID
	Role     string
	FullName string
}
