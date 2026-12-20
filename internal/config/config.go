// Package config parses the server's environment variables (SPEC.md section 2).
package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

// MinSessionSecretBytes is the shortest SESSION_SECRET the server accepts.
const MinSessionSecretBytes = 32

// Config holds the validated runtime configuration.
type Config struct {
	Port          int
	DataDir       string
	AppPassword   string
	SessionSecret string
	MaxUploadMB   int64
	CookieSecure  bool
}

// MaxUploadBytes is the audio upload limit in bytes.
func (c Config) MaxUploadBytes() int64 { return c.MaxUploadMB << 20 }

// Load reads the configuration from the process environment.
func Load() (Config, error) { return FromEnv(os.Getenv) }

// FromEnv builds a Config using getenv, reporting every problem at once.
func FromEnv(getenv func(string) string) (Config, error) {
	cfg := Config{
		Port:          8080,
		DataDir:       "/data",
		AppPassword:   getenv("APP_PASSWORD"),
		SessionSecret: getenv("SESSION_SECRET"),
		MaxUploadMB:   100,
		CookieSecure:  true,
	}
	var problems []string

	if cfg.AppPassword == "" {
		problems = append(problems, "APP_PASSWORD is required (plaintext password, or a bcrypt hash starting with \"$2\")")
	}
	switch {
	case cfg.SessionSecret == "":
		problems = append(problems, "SESSION_SECRET is required (random string of at least 32 bytes, e.g. `openssl rand -base64 48`)")
	case len(cfg.SessionSecret) < MinSessionSecretBytes:
		problems = append(problems, fmt.Sprintf("SESSION_SECRET must be at least %d bytes (got %d)", MinSessionSecretBytes, len(cfg.SessionSecret)))
	}

	if v := getenv("PORT"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 65535 {
			problems = append(problems, fmt.Sprintf("PORT must be a number between 1 and 65535 (got %q)", v))
		} else {
			cfg.Port = n
		}
	}
	if v := getenv("DATA_DIR"); v != "" {
		cfg.DataDir = v
	}
	if v := getenv("MAX_UPLOAD_MB"); v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil || n < 1 || n > 4096 {
			problems = append(problems, fmt.Sprintf("MAX_UPLOAD_MB must be a number between 1 and 4096 (got %q)", v))
		} else {
			cfg.MaxUploadMB = n
		}
	}
	if v := getenv("COOKIE_SECURE"); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			problems = append(problems, fmt.Sprintf("COOKIE_SECURE must be true or false (got %q)", v))
		} else {
			cfg.CookieSecure = b
		}
	}

	if len(problems) > 0 {
		return Config{}, fmt.Errorf("invalid configuration:\n  - %s", strings.Join(problems, "\n  - "))
	}
	return cfg, nil
}
