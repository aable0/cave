package config

import (
	"strings"
	"testing"
)

func env(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

const goodSecret = "0123456789abcdef0123456789abcdef"

func TestDefaults(t *testing.T) {
	cfg, err := FromEnv(env(map[string]string{"APP_PASSWORD": "pw", "SESSION_SECRET": goodSecret}))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Port != 8080 || cfg.DataDir != "/data" || cfg.MaxUploadMB != 100 || !cfg.CookieSecure {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}
	if cfg.MaxUploadBytes() != 100<<20 {
		t.Fatalf("MaxUploadBytes = %d", cfg.MaxUploadBytes())
	}
}

func TestOverrides(t *testing.T) {
	cfg, err := FromEnv(env(map[string]string{
		"APP_PASSWORD": "pw", "SESSION_SECRET": goodSecret,
		"PORT": "9000", "DATA_DIR": "/tmp/x", "MAX_UPLOAD_MB": "5", "COOKIE_SECURE": "false",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Port != 9000 || cfg.DataDir != "/tmp/x" || cfg.MaxUploadMB != 5 || cfg.CookieSecure {
		t.Fatalf("overrides not applied: %+v", cfg)
	}
}

func TestMissingSecretsFailWithClearMessage(t *testing.T) {
	_, err := FromEnv(env(nil))
	if err == nil {
		t.Fatal("expected an error")
	}
	for _, want := range []string{"APP_PASSWORD is required", "SESSION_SECRET is required"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not mention %q", err, want)
		}
	}
}

func TestInvalidValues(t *testing.T) {
	cases := map[string]map[string]string{
		"SESSION_SECRET must be at least 32": {"APP_PASSWORD": "pw", "SESSION_SECRET": "short"},
		"PORT must be":                       {"APP_PASSWORD": "pw", "SESSION_SECRET": goodSecret, "PORT": "abc"},
		"MAX_UPLOAD_MB must be":              {"APP_PASSWORD": "pw", "SESSION_SECRET": goodSecret, "MAX_UPLOAD_MB": "0"},
		"COOKIE_SECURE must be":              {"APP_PASSWORD": "pw", "SESSION_SECRET": goodSecret, "COOKIE_SECURE": "maybe"},
	}
	for want, vars := range cases {
		_, err := FromEnv(env(vars))
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("want error containing %q, got %v", want, err)
		}
	}
}
