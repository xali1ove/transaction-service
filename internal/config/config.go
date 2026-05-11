package config

import (
	"fmt"
	"os"
)

// Config хранит все настройки приложения в одном месте.
// Это единственный пакет, который знает про переменные окружения.
// Все остальные пакеты получают нужные им данные через конструкторы — не через os.Getenv.
type Config struct {
	DatabaseURL string // строка подключения к PostgreSQL
	Port        string // порт HTTP сервера
}

// Load читает конфигурацию из переменных окружения.
// Возвращает ошибку если обязательные переменные не заданы.
func Load() (*Config, error) {
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		return nil, fmt.Errorf("DATABASE_URL environment variable is required")
	}

	return &Config{
		DatabaseURL: dbURL,
		Port:        getEnvOrDefault("PORT", "8080"),
	}, nil
}

// getEnvOrDefault возвращает значение переменной окружения или defaultVal если она не задана
func getEnvOrDefault(key, defaultVal string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return defaultVal
}
