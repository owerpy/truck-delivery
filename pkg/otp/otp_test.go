package otp

import (
	"os"
	"testing"
)

// Код входа — это одноразовый пароль. Тест фиксирует два свойства: он всегда
// шестизначный и он не повторяется. Фиксированный код допустим только
// при разработке и только по явному требованию.
func TestGenerateIsRandomAndSixDigits(t *testing.T) {
	os.Unsetenv("APP_ENV")
	os.Unsetenv("OTP_TEST_CODE")
	g := NewGenerator()
	if g.IsFixed() {
		t.Fatal("без переменных окружения код обязан быть случайным")
	}

	seen := map[string]int{}
	const n = 5000
	for i := 0; i < n; i++ {
		c := g.Generate()
		if len(c) != 6 {
			t.Fatalf("код %q не шестизначный", c)
		}
		for _, r := range c {
			if r < '0' || r > '9' {
				t.Fatalf("код %q содержит не цифру", c)
			}
		}
		seen[c]++
	}
	// 5000 кодов из 900000 возможных: совпадений должно быть единицы.
	if len(seen) < n*9/10 {
		t.Fatalf("слишком много повторов: уникальных %d из %d", len(seen), n)
	}
	if seen["111111"] > 3 {
		t.Fatalf("111111 выпал %d раз — похоже, код не случайный", seen["111111"])
	}
	t.Logf("уникальных кодов: %d из %d", len(seen), n)
}

// Фиксированный код включается только когда совпали оба условия.
func TestFixedCodeNeedsBothConditions(t *testing.T) {
	cases := []struct {
		env, code string
		wantFixed bool
	}{
		{"development", "123456", true},
		{"production", "123456", false}, // боевой сервер — только случайный
		{"development", "", false},      // код не задан
		{"", "123456", false},           // окружение не указано
		{"production", "", false},       // обычный бой
		{"development", "12345", false}, // не шесть знаков
	}
	for _, c := range cases {
		os.Setenv("APP_ENV", c.env)
		os.Setenv("OTP_TEST_CODE", c.code)
		g := NewGenerator()
		if g.IsFixed() != c.wantFixed {
			t.Errorf("APP_ENV=%q OTP_TEST_CODE=%q: фиксированный=%v, ожидали %v",
				c.env, c.code, g.IsFixed(), c.wantFixed)
		}
		if c.wantFixed && g.Generate() != c.code {
			t.Errorf("APP_ENV=%q: ожидали код %q", c.env, c.code)
		}
	}
	os.Unsetenv("APP_ENV")
	os.Unsetenv("OTP_TEST_CODE")
}
