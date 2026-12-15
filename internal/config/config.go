// Package config loads process settings from the environment.
// Nothing is read from a file. An empty value is the same as an unset one,
// and the default applies.
package config

import (
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	defaultPort     = 8080
	defaultDataDir  = "/data"
	defaultLevel    = slog.LevelInfo
	defaultLocale   = "en"
	defaultTimezone = "UTC"
)

// Config is everything the process needs in order to boot.
type Config struct {
	// Port is the HTTP listen port (NOOK_PORT). Default 8080.
	Port int
	// BaseURL is the public origin (NOOK_BASE_URL), for example
	// https://nook.example. Empty until it is set. Web Push and notification
	// links need it; the process still serves /healthz without it.
	BaseURL string
	// DataDir is the volume root (NOOK_DATA_DIR). The database is kanban.db
	// inside it. Default /data.
	DataDir string
	// LogLevel is NOOK_LOG_LEVEL: debug, info, warn, or error. Default info.
	LogLevel slog.Level
	// DefaultLocale is the UI language for a new user (NOOK_DEFAULT_LOCALE).
	// en or ru. Default en. A user can change it in Settings.
	DefaultLocale string
	// DefaultTimezone is the time zone for a new user (NOOK_DEFAULT_TIMEZONE).
	// An IANA name. Default UTC. A user can change it in Settings.
	DefaultTimezone string
	// BootstrapUsername, BootstrapPassword, and BootstrapDisplayName create the
	// first admin when the database has no users (NOOK_BOOTSTRAP_*).
	// Leave them empty to use `nook user add` or POST /api/v1/setup instead.
	BootstrapUsername    string
	BootstrapPassword    string
	BootstrapDisplayName string
	cookieSecure         *bool
}

// CookieSecure reports whether the session cookie should set Secure.
// NOOK_COOKIE_SECURE overrides the default, which follows an https NOOK_BASE_URL.
func (c Config) CookieSecure() bool {
	if c.cookieSecure != nil {
		return *c.cookieSecure
	}
	return strings.HasPrefix(c.BaseURL, "https://")
}

// Addr is the address http.Server should bind.
func (c Config) Addr() string {
	return fmt.Sprintf(":%d", c.Port)
}

// DBPath is the SQLite file on the data volume.
func (c Config) DBPath() string {
	return filepath.Join(c.DataDir, "kanban.db")
}

// HealthURL is the local healthcheck target for this process.
func (c Config) HealthURL() string {
	return fmt.Sprintf("http://127.0.0.1:%d/healthz", c.Port)
}

// Load reads NOOK_PORT, NOOK_BASE_URL, NOOK_DATA_DIR, NOOK_LOG_LEVEL,
// NOOK_DEFAULT_LOCALE, NOOK_DEFAULT_TIMEZONE, NOOK_COOKIE_SECURE, and
// NOOK_BOOTSTRAP_USERNAME, NOOK_BOOTSTRAP_PASSWORD, NOOK_BOOTSTRAP_DISPLAY_NAME.
func Load() (Config, error) {
	port, err := parsePort(os.Getenv("NOOK_PORT"))
	if err != nil {
		return Config{}, err
	}
	base, err := parseBaseURL(os.Getenv("NOOK_BASE_URL"))
	if err != nil {
		return Config{}, err
	}
	dir, err := parseDataDir(os.Getenv("NOOK_DATA_DIR"))
	if err != nil {
		return Config{}, err
	}
	level, err := parseLevel(os.Getenv("NOOK_LOG_LEVEL"))
	if err != nil {
		return Config{}, err
	}
	locale, err := parseLocale(os.Getenv("NOOK_DEFAULT_LOCALE"))
	if err != nil {
		return Config{}, err
	}
	zone, err := parseTimezone(os.Getenv("NOOK_DEFAULT_TIMEZONE"))
	if err != nil {
		return Config{}, err
	}
	secure, err := parseCookieSecure(os.Getenv("NOOK_COOKIE_SECURE"))
	if err != nil {
		return Config{}, err
	}
	return Config{
		Port:                 port,
		BaseURL:              base,
		DataDir:              dir,
		LogLevel:             level,
		DefaultLocale:        locale,
		DefaultTimezone:      zone,
		BootstrapUsername:    strings.TrimSpace(os.Getenv("NOOK_BOOTSTRAP_USERNAME")),
		BootstrapPassword:    os.Getenv("NOOK_BOOTSTRAP_PASSWORD"),
		BootstrapDisplayName: strings.TrimSpace(os.Getenv("NOOK_BOOTSTRAP_DISPLAY_NAME")),
		cookieSecure:         secure,
	}, nil
}

func parseCookieSecure(raw string) (*bool, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "":
		return nil, nil
	case "1", "true", "yes", "on":
		v := true
		return &v, nil
	case "0", "false", "no", "off":
		v := false
		return &v, nil
	default:
		return nil, fmt.Errorf("NOOK_COOKIE_SECURE: must be true or false")
	}
}

func parsePort(raw string) (int, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return defaultPort, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 1 || n > 65535 {
		return 0, fmt.Errorf("NOOK_PORT: must be a port from 1 to 65535")
	}
	return n, nil
}

func parseBaseURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", fmt.Errorf("NOOK_BASE_URL: %w", err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return "", fmt.Errorf("NOOK_BASE_URL: scheme must be http or https")
	}
	if u.Host == "" || u.Hostname() == "" {
		return "", fmt.Errorf("NOOK_BASE_URL: host is required")
	}
	if u.User != nil {
		return "", fmt.Errorf("NOOK_BASE_URL: userinfo is not allowed")
	}
	if u.RawQuery != "" || u.Fragment != "" {
		return "", fmt.Errorf("NOOK_BASE_URL: must be an origin, without a query or fragment")
	}
	if strings.Trim(u.Path, "/") != "" {
		return "", fmt.Errorf("NOOK_BASE_URL: must be an origin, without a path")
	}
	u.Path = ""
	u.RawPath = ""
	return u.String(), nil
}

func parseDataDir(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return defaultDataDir, nil
	}
	return filepath.Clean(raw), nil
}

func parseLocale(raw string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "en":
		return defaultLocale, nil
	case "ru":
		return "ru", nil
	default:
		return "", fmt.Errorf("NOOK_DEFAULT_LOCALE: must be en or ru")
	}
}

func parseTimezone(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return defaultTimezone, nil
	}
	if _, err := time.LoadLocation(raw); err != nil {
		return "", fmt.Errorf("NOOK_DEFAULT_TIMEZONE: must be an IANA time zone name")
	}
	return raw, nil
}

func parseLevel(raw string) (slog.Level, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "info":
		return defaultLevel, nil
	case "debug":
		return slog.LevelDebug, nil
	case "warn", "warning":
		return slog.LevelWarn, nil
	case "error":
		return slog.LevelError, nil
	default:
		return 0, fmt.Errorf("NOOK_LOG_LEVEL: must be debug, info, warn, or error")
	}
}
