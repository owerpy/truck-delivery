package adminauth

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"

	"github.com/google/uuid"
)

// TelegramStaff — сотрудник, которому бот открывает панель.
type TelegramStaff struct {
	UserID   uuid.UUID
	Phone    string
	Login    StaffLogin
	PassMark string // отпечаток пароля прошлого входа; пусто — ещё не входил
}

// PassMark — отпечаток действующего пароля сотрудника. По нему видно, что пароль
// с прошлого входа не сменили. Без ключа сервера подобрать по нему пароль нельзя.
func PassMark(s StaffLogin, key string) string {
	want := s.Hash
	if s.UsesShared() {
		want = secret()
	}
	if want == "" || key == "" {
		return ""
	}
	m := hmac.New(sha256.New, []byte(key))
	m.Write([]byte("staff-telegram:" + want))
	return hex.EncodeToString(m.Sum(nil))
}

// Trusted — пароль уже вводили и с тех пор не меняли.
func (t TelegramStaff) Trusted(key string) bool {
	mark := PassMark(t.Login, key)
	return mark != "" && hmac.Equal([]byte(mark), []byte(t.PassMark))
}
