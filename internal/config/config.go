package config

import (
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var validSchemaRe = regexp.MustCompile(`^[a-z_][a-z0-9_]*$`)

// Config holds all 12-factor environment configuration for the Notification Service.
type Config struct {
	Port      string
	AppURL    string
	LogLevel  string
	LogFormat string

	APIKeys []string

	WorkerConcurrency int
	RetryMaxAttempts  int
	RetryBaseDelay    time.Duration

	DatabaseURL   string
	DBSchema      string
	DBMaxOpen     int
	DBMaxIdle     int
	DBAutoMigrate bool

	Resend   ResendConfig
	SMTP     SMTPConfig
	Discord  DiscordConfig
	Telegram TelegramConfig
}

type ResendConfig struct {
	Enabled   bool
	BaseURL   string
	APIKey    string
	FromEmail string
}

type SMTPConfig struct {
	Enabled   bool
	Host      string
	Port      string
	Username  string
	Password  string
	FromEmail string
}

type DiscordConfig struct {
	Enabled           bool
	DefaultWebhookURL string
	Username          string
	AvatarURL         string
}

type TelegramConfig struct {
	Enabled       bool
	APIBaseURL    string
	BotToken      string
	DefaultChatID string
}

// Load reads configuration strictly from environment variables.
func Load() (*Config, error) {
	cfg := &Config{
		Port:              getEnv("PORT", "8081"),
		AppURL:            strings.TrimRight(getEnv("APP_URL", "http://localhost:8081"), "/"),
		LogLevel:          getEnv("LOG_LEVEL", "info"),
		LogFormat:         getEnv("LOG_FORMAT", "json"),
		APIKeys:           splitCSV(os.Getenv("API_KEYS")),
		WorkerConcurrency: getEnvInt("WORKER_CONCURRENCY", 4),
		RetryMaxAttempts:  getEnvInt("RETRY_MAX_ATTEMPTS", 3),
		RetryBaseDelay:    time.Duration(getEnvInt("RETRY_BASE_DELAY_MS", 500)) * time.Millisecond,

		DatabaseURL:   os.Getenv("DATABASE_URL"),
		DBSchema:      getEnv("DB_SCHEMA", "notifications"),
		DBMaxOpen:     getEnvInt("DB_MAX_OPEN_CONNS", 15),
		DBMaxIdle:     getEnvInt("DB_MAX_IDLE_CONNS", 5),
		DBAutoMigrate: getEnvBool("DB_AUTO_MIGRATE", true),

		Resend: ResendConfig{
			Enabled:   getEnvBool("RESEND_ENABLED", false),
			BaseURL:   strings.TrimRight(getEnv("RESEND_BASE_URL", "https://api.resend.com"), "/"),
			APIKey:    os.Getenv("RESEND_API_KEY"),
			FromEmail: getEnv("RESEND_FROM_EMAIL", "onboarding@resend.dev"),
		},
		SMTP: SMTPConfig{
			Enabled:   getEnvBool("SMTP_ENABLED", false),
			Host:      getEnv("SMTP_HOST", "smtp.gmail.com"),
			Port:      getEnv("SMTP_PORT", "587"),
			Username:  os.Getenv("SMTP_USERNAME"),
			Password:  os.Getenv("SMTP_PASSWORD"),
			FromEmail: os.Getenv("SMTP_FROM_EMAIL"),
		},
		Discord: DiscordConfig{
			Enabled:           getEnvBool("DISCORD_ENABLED", false),
			DefaultWebhookURL: os.Getenv("DISCORD_DEFAULT_WEBHOOK_URL"),
			Username:          getEnv("DISCORD_USERNAME", "Notification Bot"),
			AvatarURL:         os.Getenv("DISCORD_AVATAR_URL"),
		},
		Telegram: TelegramConfig{
			Enabled:       getEnvBool("TELEGRAM_ENABLED", false),
			APIBaseURL:    strings.TrimRight(getEnv("TELEGRAM_API_BASE_URL", "https://api.telegram.org"), "/"),
			BotToken:      os.Getenv("TELEGRAM_BOT_TOKEN"),
			DefaultChatID: os.Getenv("TELEGRAM_DEFAULT_CHAT_ID"),
		},
	}

	if !validSchemaRe.MatchString(cfg.DBSchema) {
		return nil, fmt.Errorf("invalid DB_SCHEMA %q: must match ^[a-z_][a-z0-9_]*$", cfg.DBSchema)
	}
	if len(cfg.APIKeys) == 0 {
		return nil, fmt.Errorf("API_KEYS must be set")
	}
	if cfg.WorkerConcurrency <= 0 {
		cfg.WorkerConcurrency = 4
	}
	if cfg.RetryMaxAttempts <= 0 {
		cfg.RetryMaxAttempts = 3
	}
	return cfg, nil
}

func getEnv(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func getEnvInt(key string, fallback int) int {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return fallback
	}
	return n
}

func getEnvBool(key string, fallback bool) bool {
	v := strings.TrimSpace(strings.ToLower(os.Getenv(key)))
	if v == "" {
		return fallback
	}
	return v == "true" || v == "1" || v == "yes"
}

func splitCSV(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if trimmed := strings.TrimSpace(p); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}
