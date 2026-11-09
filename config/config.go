package config

import (
	"fmt"
	"os"
	"strconv"
	"time"
)

type Config struct {
	App      AppConfig
	Postgres PostgresConfig
	JWT      JWTConfig
	SMS      SMSConfig
}

type AppConfig struct {
	Env  string
	Port int
}

type PostgresConfig struct {
	Host     string
	Port     int
	User     string
	Password string
	DBName   string
	SSLMode  string
	MaxConns int
	MinConns int
}

type JWTConfig struct {
	Secret string
	// Сколько живут токены. Раньше время было зашито в коде (15 минут
	// на доступ), а переменные в docker-compose не читались вовсе —
	// админа выбивало каждые четверть часа, сколько ни правь .env.
	AccessTTL  time.Duration
	RefreshTTL time.Duration
}

type SMSConfig struct {
	Provider string // stub | eskiz
	Email    string
	Password string
}

func (c PostgresConfig) DSN() string {
	maxConns := c.MaxConns
	if maxConns <= 0 {
		maxConns = 20
	}
	minConns := c.MinConns
	if minConns < 0 {
		minConns = 0
	}
	return fmt.Sprintf(
		"host=%s port=%d user=%s password=%s dbname=%s sslmode=%s pool_max_conns=%d pool_min_conns=%d",
		c.Host, c.Port, c.User, c.Password, c.DBName, c.SSLMode, maxConns, minConns,
	)
}

// Load читает конфигурацию из переменных окружения (единый источник правды,
// согласованный с docker-compose). Файл config.yaml больше не используется.
func Load(_ string) (*Config, error) {
	cfg := &Config{
		App: AppConfig{
			Env:  getEnv("APP_ENV", "production"),
			Port: getEnvInt("APP_PORT", 8080),
		},
		Postgres: PostgresConfig{
			Host:     getEnv("POSTGRES_HOST", "localhost"),
			Port:     getEnvInt("POSTGRES_PORT", 5432),
			User:     getEnv("POSTGRES_USER", "truck"),
			Password: getEnv("POSTGRES_PASSWORD", ""),
			DBName:   getEnv("POSTGRES_DB", "truck_delivery"),
			SSLMode:  getEnv("POSTGRES_SSLMODE", "disable"),
			MaxConns: getEnvInt("POSTGRES_MAX_CONNS", 20),
			MinConns: getEnvInt("POSTGRES_MIN_CONNS", 5),
		},
		JWT: JWTConfig{
			Secret:     getEnv("JWT_SECRET", ""),
			AccessTTL:  time.Duration(getEnvInt("JWT_ACCESS_TTL_HOURS", 24)) * time.Hour,
			RefreshTTL: time.Duration(getEnvInt("JWT_REFRESH_TTL_DAYS", 30)) * 24 * time.Hour,
		},
		SMS: SMSConfig{
			Provider: getEnv("SMS_PROVIDER", "stub"),
			Email:    getEnv("SMS_EMAIL", ""),
			Password: getEnv("SMS_PASSWORD", ""),
		},
	}
	return cfg, nil
}

func getEnv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func getEnvInt(key string, def int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}
