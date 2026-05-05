package config

import (
	"fmt"
	"os"
)

type Config struct {
	Port      string
	DatabaseURL string
}

func Load() (Config, error) {
	cfg := Config{
		Port:        getenv("PORT", "8900"),
		DatabaseURL: os.Getenv("DATABASE_URL"),
	}

	if cfg.DatabaseURL == "" {
		return Config{}, fmt.Errorf("DATABASE_URL is required")
	}

	return cfg, nil
}

func getenv(key, fallback string) string {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	return v
}
