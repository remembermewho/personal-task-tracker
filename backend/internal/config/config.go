package config

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"time"
)

type Config struct {
	Env             string
	AppURL          string
	HTTPAddr        string
	DatabaseURL     string
	SessionSecret   []byte
	BotToken        string
	BotUsername     string
	AdminLogin      string
	AdminPassword   string
	DefaultTimezone string
}

func (c Config) IsProduction() bool {
	return c.Env == "production"
}

func Load() (Config, error) {
	cfg := Config{
		Env:             getenv("APP_ENV", "development"),
		AppURL:          strings.TrimRight(getenv("APP_URL", "http://localhost:5173"), "/"),
		HTTPAddr:        getenv("HTTP_ADDR", ":8080"),
		DatabaseURL:     strings.TrimSpace(os.Getenv("DATABASE_URL")),
		SessionSecret:   []byte(strings.TrimSpace(os.Getenv("SESSION_SECRET"))),
		BotToken:        strings.TrimSpace(os.Getenv("BOT_TOKEN")),
		BotUsername:     strings.TrimPrefix(strings.TrimSpace(os.Getenv("BOT_USERNAME")), "@"),
		AdminLogin:      strings.ToLower(strings.TrimSpace(os.Getenv("ADMIN_LOGIN"))),
		AdminPassword:   os.Getenv("ADMIN_PASSWORD"),
		DefaultTimezone: getenv("DEFAULT_TIMEZONE", "Asia/Bishkek"),
	}

	var errs []error
	if cfg.DatabaseURL == "" {
		errs = append(errs, errors.New("DATABASE_URL is required"))
	}
	if len(cfg.SessionSecret) == 0 {
		errs = append(errs, errors.New("SESSION_SECRET is required"))
	} else if len(cfg.SessionSecret) < 32 {
		errs = append(errs, errors.New("SESSION_SECRET must be at least 32 characters long"))
	}
	if cfg.Env != "production" && cfg.Env != "development" {
		errs = append(errs, fmt.Errorf("APP_ENV must be production or development, got %q", cfg.Env))
	}
	if _, err := time.LoadLocation(cfg.DefaultTimezone); err != nil {
		errs = append(errs, fmt.Errorf("DEFAULT_TIMEZONE is invalid: %w", err))
	}
	if cfg.BotToken != "" && cfg.BotUsername == "" {
		errs = append(errs, errors.New("BOT_USERNAME is required when BOT_TOKEN is set"))
	}
	return cfg, errors.Join(errs...)
}

func getenv(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}
