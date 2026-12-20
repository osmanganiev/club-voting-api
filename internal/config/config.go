package config

import (
	"errors"
	"os"
)

// Config хранит настройки сервиса, прочитанные из переменных окружения.
type Config struct {
	Port        string
	DatabaseURL string
}

// Load читает конфигурацию. Секреты (пароль БД) в код не зашиваются.
func Load() (Config, error) {
	cfg := Config{
		Port:        os.Getenv("PORT"),
		DatabaseURL: os.Getenv("DATABASE_URL"),
	}
	if cfg.Port == "" {
		cfg.Port = "8080"
	}
	if cfg.DatabaseURL == "" {
		return Config{}, errors.New("DATABASE_URL is not set")
	}
	return cfg, nil
}
