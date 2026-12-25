package adminauth

import (
	"errors"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"
)

// Границы личного пароля. Верхняя — предел bcrypt: длиннее он не принимает.
const (
	MinStaffPassword = 8
	maxStaffBytes    = 72
)

var ErrBadStaffPassword = errors.New("пароль должен быть от 8 символов и не длиннее 72, без пробелов по краям")

// HashStaff готовит личный пароль сотрудника к записи в базу.
func HashStaff(password string) (string, error) {
	if password != strings.TrimSpace(password) || utf8.RuneCountInString(password) < MinStaffPassword ||
		len(password) > maxStaffBytes {
		return "", ErrBadStaffPassword
	}
	h, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	return string(h), err
}

// StaffLogin — что известно о человеке, который входит в панель.
type StaffLogin struct {
	Hash    string // личный пароль; пусто — не задан
	Role    string // роль в команде; пусто — в команде не числится
	Enabled bool   // включены ли личные доступы
}

// UsesShared — входит ли человек с паролем сервера. Так входит владелец без
// личного пароля и любой администратор, пока личные доступы не включены.
func (s StaffLogin) UsesShared() bool {
	return s.Hash == "" && (!s.Enabled || s.Role == "owner")
}

// CheckStaff проверяет пароль при входе. У кого есть личный — подходит только
// он: иначе знающий пароль сервера входил бы за любого сотрудника.
func CheckStaff(s StaffLogin, password string) bool {
	if s.UsesShared() {
		return Check(password)
	}
	if s.Hash == "" || password == "" {
		return false
	}
	return bcrypt.CompareHashAndPassword([]byte(s.Hash), []byte(password)) == nil
}

// Guard ограничивает подбор пароля: после max ошибок подряд номер ждёт wait.
type Guard struct {
	mu   sync.Mutex
	max  int
	wait time.Duration
	now  func() time.Time
	m    map[string]*tries
}

type tries struct {
	n    int
	last time.Time
}

func NewGuard(max int, wait time.Duration) *Guard {
	return &Guard{max: max, wait: wait, now: time.Now, m: map[string]*tries{}}
}

// Blocked — исчерпаны ли попытки. Просроченные записи заодно убирает.
func (g *Guard) Blocked(key string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	now := g.now()
	for k, t := range g.m {
		if now.Sub(t.last) >= g.wait {
			delete(g.m, k)
		}
	}
	t := g.m[key]
	return t != nil && t.n >= g.max
}

func (g *Guard) Fail(key string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	t := g.m[key]
	if t == nil {
		t = &tries{}
		g.m[key] = t
	}
	t.n++
	t.last = g.now()
}

func (g *Guard) Success(key string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	delete(g.m, key)
}
