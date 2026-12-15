package config

import (
	"log/slog"
	"testing"
)

func TestLoadDefaults(t *testing.T) {
	t.Setenv("NOOK_PORT", "")
	t.Setenv("NOOK_BASE_URL", "")
	t.Setenv("NOOK_DATA_DIR", "")
	t.Setenv("NOOK_LOG_LEVEL", "")
	t.Setenv("NOOK_DEFAULT_LOCALE", "")
	t.Setenv("NOOK_DEFAULT_TIMEZONE", "")
	t.Setenv("NOOK_COOKIE_SECURE", "")
	t.Setenv("NOOK_BOOTSTRAP_USERNAME", "")
	t.Setenv("NOOK_BOOTSTRAP_PASSWORD", "")
	t.Setenv("NOOK_BOOTSTRAP_DISPLAY_NAME", "")

	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Port != 8080 {
		t.Fatalf("port %d", cfg.Port)
	}
	if cfg.BaseURL != "" {
		t.Fatalf("base url %q", cfg.BaseURL)
	}
	if cfg.DataDir != "/data" {
		t.Fatalf("data dir %q", cfg.DataDir)
	}
	if cfg.LogLevel != slog.LevelInfo {
		t.Fatalf("level %v", cfg.LogLevel)
	}
	if cfg.DefaultLocale != "en" {
		t.Fatalf("locale %q", cfg.DefaultLocale)
	}
	if cfg.DefaultTimezone != "UTC" {
		t.Fatalf("timezone %q", cfg.DefaultTimezone)
	}
	if cfg.CookieSecure() {
		t.Fatal("cookie secure default")
	}
	if cfg.BootstrapUsername != "" || cfg.BootstrapPassword != "" {
		t.Fatalf("bootstrap %+v", cfg)
	}
	if cfg.Addr() != ":8080" {
		t.Fatalf("addr %q", cfg.Addr())
	}
	if cfg.DBPath() != "/data/kanban.db" {
		t.Fatalf("db path %q", cfg.DBPath())
	}
	if cfg.HealthURL() != "http://127.0.0.1:8080/healthz" {
		t.Fatalf("health url %q", cfg.HealthURL())
	}
}

func TestLoadOverrides(t *testing.T) {
	t.Setenv("NOOK_PORT", "9090")
	t.Setenv("NOOK_BASE_URL", "https://nook.example/")
	t.Setenv("NOOK_DATA_DIR", "data")
	t.Setenv("NOOK_LOG_LEVEL", "debug")
	t.Setenv("NOOK_DEFAULT_LOCALE", "ru")
	t.Setenv("NOOK_DEFAULT_TIMEZONE", "Europe/Moscow")

	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Port != 9090 || cfg.Addr() != ":9090" {
		t.Fatalf("port %+v", cfg)
	}
	if cfg.BaseURL != "https://nook.example" {
		t.Fatalf("base url %q", cfg.BaseURL)
	}
	if cfg.DataDir != "data" || cfg.DBPath() != "data/kanban.db" {
		t.Fatalf("data %+v", cfg)
	}
	if cfg.LogLevel != slog.LevelDebug {
		t.Fatalf("level %v", cfg.LogLevel)
	}
	if cfg.DefaultLocale != "ru" || cfg.DefaultTimezone != "Europe/Moscow" {
		t.Fatalf("locale/zone %+v", cfg)
	}
	if !cfg.CookieSecure() {
		t.Fatal("https base url should set a secure cookie")
	}
	if cfg.HealthURL() != "http://127.0.0.1:9090/healthz" {
		t.Fatalf("health url %q", cfg.HealthURL())
	}
}

func TestLoadRejectsBadValues(t *testing.T) {
	cases := []struct {
		name string
		env  map[string]string
	}{
		{"port letters", map[string]string{"NOOK_PORT": "nope"}},
		{"port zero", map[string]string{"NOOK_PORT": "0"}},
		{"port high", map[string]string{"NOOK_PORT": "70000"}},
		{"base scheme", map[string]string{"NOOK_BASE_URL": "ftp://nook.example"}},
		{"base path", map[string]string{"NOOK_BASE_URL": "https://nook.example/board"}},
		{"base query", map[string]string{"NOOK_BASE_URL": "https://nook.example?x=1"}},
		{"base user", map[string]string{"NOOK_BASE_URL": "https://user:pass@nook.example"}},
		{"level", map[string]string{"NOOK_LOG_LEVEL": "verbose"}},
		{"locale", map[string]string{"NOOK_DEFAULT_LOCALE": "fr"}},
		{"timezone", map[string]string{"NOOK_DEFAULT_TIMEZONE": "Not/AZone"}},
		{"cookie", map[string]string{"NOOK_COOKIE_SECURE": "maybe"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("NOOK_PORT", "")
			t.Setenv("NOOK_BASE_URL", "")
			t.Setenv("NOOK_DATA_DIR", "")
			t.Setenv("NOOK_LOG_LEVEL", "")
			t.Setenv("NOOK_DEFAULT_LOCALE", "")
			t.Setenv("NOOK_DEFAULT_TIMEZONE", "")
			for k, v := range tc.env {
				t.Setenv(k, v)
			}
			if _, err := Load(); err == nil {
				t.Fatal("expected error")
			}
		})
	}
}

func TestCookieSecureOverride(t *testing.T) {
	t.Setenv("NOOK_BASE_URL", "https://nook.example")
	t.Setenv("NOOK_COOKIE_SECURE", "false")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.CookieSecure() {
		t.Fatal("explicit false should win over https")
	}
}

func TestParseLevelWarningAlias(t *testing.T) {
	t.Setenv("NOOK_LOG_LEVEL", "warning")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.LogLevel != slog.LevelWarn {
		t.Fatalf("level %v", cfg.LogLevel)
	}
}
