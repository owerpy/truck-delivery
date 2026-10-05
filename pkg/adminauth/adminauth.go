// Package adminauth — проверка пароля администратора.
//
// Код подтверждения в системе тестовый и одинаковый для всех, поэтому для
// админа одного кода мало: зная номер, войти смог бы любой. Пароль задаётся
// на сервере и к базе отношения не имеет — скомпрометированная БД его не выдаёт.
package adminauth

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"os"
	"strings"

	"golang.org/x/crypto/bcrypt"
)

// Enabled — задан ли пароль. Если нет, вход админа запрещаем:
// лучше временно потерять доступ, чем оставить вход по общему коду.
func Enabled() bool { return secret() != "" }

func secret() string {
	if h := strings.TrimSpace(os.Getenv("ADMIN_PASSWORD_HASH")); h != "" {
		return h
	}
	return strings.TrimSpace(os.Getenv("ADMIN_PASSWORD"))
}

// Check сравнивает введённый пароль с заданным на сервере.
// Поддерживает и bcrypt-хеш (ADMIN_PASSWORD_HASH), и обычный пароль
// (ADMIN_PASSWORD) — сравнение в обоих случаях устойчиво к подбору по времени.
func Check(password string) bool {
	want := secret()
	if want == "" || password == "" {
		return false
	}
	if strings.HasPrefix(want, "$2a$") || strings.HasPrefix(want, "$2b$") ||
		strings.HasPrefix(want, "$2y$") {
		return bcrypt.CompareHashAndPassword([]byte(want), []byte(password)) == nil
	}
	// Сравниваем хеши одинаковой длины, чтобы время сравнения не зависело
	// от того, насколько совпало начало строки.
	a := sha256.Sum256([]byte(password))
	b := sha256.Sum256([]byte(want))
	return subtle.ConstantTimeCompare(a[:], b[:]) == 1
}

// HashPreview — короткий отпечаток пароля, безопасно для логов.
func HashPreview() string {
	s := secret()
	if s == "" {
		return ""
	}
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])[:8]
}
