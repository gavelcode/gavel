package config

import (
	"fmt"
	"os"
	"strconv"
	"time"
)

const (
	defaultSessionCookie  = "gavel_session"
	defaultAPITokenPrefix = "gav_"
	maxSessionTTLHours    = 24 * 365
	dirPermissions        = 0o755
)

type Config struct {
	Addr string

	DatabaseURL string
	DataDir     string
	SARIFDir    string

	AdminPassword string

	SessionTTL    time.Duration
	SessionCookie string
	SecureCookies bool

	APITokenPrefix string
}

func Load() (*Config, error) {
	dataDir := getenv("GAVEL_DATA_DIR", "./data")
	if err := os.MkdirAll(dataDir, dirPermissions); err != nil {
		return nil, fmt.Errorf("create data dir: %w", err)
	}
	sarifDir := dataDir + "/analyses"
	if err := os.MkdirAll(sarifDir, dirPermissions); err != nil {
		return nil, fmt.Errorf("create sarif dir: %w", err)
	}

	ttlText := getenv("GAVEL_SESSION_TTL_HOURS", "168")
	ttlHours, err := strconv.Atoi(ttlText)
	if err != nil || ttlHours < 1 || ttlHours > maxSessionTTLHours {
		return nil, fmt.Errorf("GAVEL_SESSION_TTL_HOURS %q is not a whole number of hours from 1 to %d", ttlText, maxSessionTTLHours)
	}
	secureText := getenv("GAVEL_SECURE_COOKIES", "false")
	secure, err := strconv.ParseBool(secureText)
	if err != nil {
		return nil, fmt.Errorf("GAVEL_SECURE_COOKIES %q is not true or false", secureText)
	}

	return &Config{
		Addr:           getenv("GAVEL_ADDR", ":8080"),
		DatabaseURL:    getenv("GAVEL_DATABASE_URL", "postgres://localhost:5432/gavel?sslmode=disable"),
		AdminPassword:  getenv("GAVEL_ADMIN_PASSWORD", ""),
		DataDir:        dataDir,
		SARIFDir:       sarifDir,
		SessionTTL:     time.Duration(ttlHours) * time.Hour,
		SessionCookie:  defaultSessionCookie,
		SecureCookies:  secure,
		APITokenPrefix: defaultAPITokenPrefix,
	}, nil
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
