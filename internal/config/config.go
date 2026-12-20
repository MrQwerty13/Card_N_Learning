package config

import (
	"fmt"
	"os"
	"strings"
)

// Config holds application settings loaded from environment variables.
type Config struct {
	Host              string
	Port              string
	DBPath            string
	TranslateProvider string
}

// Load reads configuration from the environment with sensible defaults.
func Load() (Config, error) {
	cfg := Config{
		Host:              getEnv("HOST", "127.0.0.1"),
		Port:              getEnv("PORT", "8080"),
		DBPath:            getEnv("DB_PATH", "./data/app.db"),
		TranslateProvider: strings.ToLower(getEnv("TRANSLATE_PROVIDER", "mymemory")),
	}
	if err := cfg.validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func (c Config) validate() error {
	if strings.ContainsAny(c.Host, " \t\n") {
		return fmt.Errorf("config: invalid HOST %q", c.Host)
	}
	if c.Port == "" {
		return fmt.Errorf("config: PORT must not be empty")
	}
	if c.DBPath == "" {
		return fmt.Errorf("config: DB_PATH must not be empty")
	}
	switch c.TranslateProvider {
	case "mymemory", "none", "fake":
	default:
		return fmt.Errorf("config: unknown TRANSLATE_PROVIDER %q (supported: mymemory, none, fake)", c.TranslateProvider)
	}
	return nil
}

// Addr returns the host:port pair the HTTP server should listen on.
func (c Config) Addr() string {
	return c.Host + ":" + c.Port
}

func getEnv(key, def string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return def
}
