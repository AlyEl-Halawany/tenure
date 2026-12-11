// Package config reads runtime configuration from the environment. Every
// value has a documented default except the ones with no safe default
// (database URL, token secret), which are required.
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	HTTPAddr        string
	DatabaseURL     string
	TokenSecret     []byte
	AccessTokenTTL  time.Duration
	RefreshTokenTTL time.Duration
	ShutdownGrace   time.Duration
	LogLevel        slog.Level
	LogFormat       string

	WorkerInterval    time.Duration
	WorkerBatch       int
	WorkerMaxAttempts int
	WorkerBaseBackoff time.Duration

	PushProvider string

	// AllowedOrigins lists the browser origins permitted by CORS. Empty means
	// no cross-origin access, which is right for a native-only deployment.
	AllowedOrigins []string
}

func Load() (Config, error) {
	cfg := Config{
		HTTPAddr:          get("TENURE_HTTP_ADDR", ":8080"),
		DatabaseURL:       os.Getenv("TENURE_DATABASE_URL"),
		AccessTokenTTL:    getDuration("TENURE_ACCESS_TOKEN_TTL", 15*time.Minute),
		RefreshTokenTTL:   getDuration("TENURE_REFRESH_TOKEN_TTL", 30*24*time.Hour),
		ShutdownGrace:     getDuration("TENURE_SHUTDOWN_GRACE", 10*time.Second),
		LogFormat:         get("TENURE_LOG_FORMAT", "json"),
		WorkerInterval:    getDuration("TENURE_WORKER_INTERVAL", 5*time.Second),
		WorkerBatch:       getInt("TENURE_WORKER_BATCH", 100),
		WorkerMaxAttempts: getInt("TENURE_WORKER_MAX_ATTEMPTS", 3),
		WorkerBaseBackoff: getDuration("TENURE_WORKER_BASE_BACKOFF", 250*time.Millisecond),
		PushProvider:      get("TENURE_PUSH_PROVIDER", "log"),
		AllowedOrigins:    splitList(os.Getenv("TENURE_ALLOWED_ORIGINS")),
	}

	secret := os.Getenv("TENURE_TOKEN_SECRET")
	if secret == "" {
		return Config{}, errors.New("TENURE_TOKEN_SECRET is required")
	}
	if len(secret) < 32 {
		return Config{}, errors.New("TENURE_TOKEN_SECRET must be at least 32 characters")
	}
	cfg.TokenSecret = []byte(secret)

	if cfg.DatabaseURL == "" {
		return Config{}, errors.New("TENURE_DATABASE_URL is required")
	}

	switch level := strings.ToLower(get("TENURE_LOG_LEVEL", "info")); level {
	case "debug":
		cfg.LogLevel = slog.LevelDebug
	case "info":
		cfg.LogLevel = slog.LevelInfo
	case "warn":
		cfg.LogLevel = slog.LevelWarn
	case "error":
		cfg.LogLevel = slog.LevelError
	default:
		return Config{}, fmt.Errorf("TENURE_LOG_LEVEL %q is not one of debug, info, warn, error", level)
	}

	switch cfg.PushProvider {
	case "log", "expo":
	default:
		return Config{}, fmt.Errorf("TENURE_PUSH_PROVIDER %q is not one of log, expo", cfg.PushProvider)
	}

	return cfg, nil
}

// Logger builds the structured logger described by the configuration.
func (c Config) Logger() *slog.Logger {
	opts := &slog.HandlerOptions{Level: c.LogLevel}
	var handler slog.Handler
	if c.LogFormat == "text" {
		handler = slog.NewTextHandler(os.Stdout, opts)
	} else {
		handler = slog.NewJSONHandler(os.Stdout, opts)
	}
	return slog.New(handler)
}

func splitList(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func get(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func getDuration(key string, fallback time.Duration) time.Duration {
	raw := os.Getenv(key)
	if raw == "" {
		return fallback
	}
	parsed, err := time.ParseDuration(raw)
	if err != nil {
		return fallback
	}
	return parsed
}

func getInt(key string, fallback int) int {
	raw := os.Getenv(key)
	if raw == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(raw)
	if err != nil {
		return fallback
	}
	return parsed
}
