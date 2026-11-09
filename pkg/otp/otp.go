package otp

import (
	"crypto/rand"
	"math/big"
	"os"
	"strings"
)

// Код подтверждения входа.
//
// Раньше здесь всегда возвращалось 111111: удобно при разработке, но на бою
// это означает, что войти под чужим номером может кто угодно. Теперь код
// случайный, а фиксированный остаётся только в режиме разработки — и только
// если это явно включено.

type Generator struct{ fixed string }

// NewGenerator читает режим из окружения один раз при старте.
//
// Фиксированный код включается, только когда APP_ENV=development И задан
// OTP_TEST_CODE. Двух условий сразу — чтобы случайная переменная на боевом
// сервере не открыла вход всем подряд.
func NewGenerator() *Generator {
	env := strings.ToLower(strings.TrimSpace(os.Getenv("APP_ENV")))
	code := strings.TrimSpace(os.Getenv("OTP_TEST_CODE"))
	if (env == "development" || env == "dev" || env == "local") &&
		len(code) == 6 && allDigits(code) {
		return &Generator{fixed: code}
	}
	return &Generator{}
}

// Generate возвращает шестизначный код.
func (g *Generator) Generate() string {
	if g.fixed != "" {
		return g.fixed
	}
	// crypto/rand, а не math/rand: код — это пароль на один вход,
	// предсказуемый генератор свёл бы защиту на нет.
	n, err := rand.Int(rand.Reader, big.NewInt(900000))
	if err != nil {
		// Источник случайности недоступен — лучше честно отдать пустой код
		// и не пустить человека, чем выдать предсказуемый.
		return ""
	}
	return formatSix(n.Int64() + 100000)
}

// IsFixed — включён ли тестовый код. Нужно, чтобы написать об этом в лог
// при старте: иначе легко не заметить, что на сервере открыт вход по коду.
func (g *Generator) IsFixed() bool { return g.fixed != "" }

func allDigits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return len(s) > 0
}

func formatSix(v int64) string {
	b := [6]byte{}
	for i := 5; i >= 0; i-- {
		b[i] = byte('0' + v%10)
		v /= 10
	}
	return string(b[:])
}
