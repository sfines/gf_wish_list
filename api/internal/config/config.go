// Package config reads the service configuration from the environment.
package config

import (
	"fmt"
	"sort"
	"strings"
)

// Config is the service configuration. Secrets come from the environment
// (Secret Manager in production, a git-ignored file in development); nothing
// here is committed.
type Config struct {
	Port              string
	DatabaseURL       string
	SupabaseURL       string
	SupabaseAnonKey   string
	SupabaseJWTSecret string // HS256 projects; may be empty when only ES256 keys are used
}

// Load reads and validates the environment through getenv.
func Load(getenv func(string) string) (Config, error) {
	c := Config{
		Port:              getenv("PORT"),
		DatabaseURL:       getenv("DATABASE_URL"),
		SupabaseURL:       strings.TrimRight(getenv("SUPABASE_URL"), "/"),
		SupabaseAnonKey:   getenv("SUPABASE_ANON_KEY"),
		SupabaseJWTSecret: getenv("SUPABASE_JWT_SECRET"),
	}
	if c.Port == "" {
		c.Port = "8080"
	}
	var missing []string
	for name, v := range map[string]string{
		"DATABASE_URL": c.DatabaseURL, "SUPABASE_URL": c.SupabaseURL, "SUPABASE_ANON_KEY": c.SupabaseAnonKey,
	} {
		if v == "" {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		sort.Strings(missing)
		return Config{}, fmt.Errorf("missing required environment: %s", strings.Join(missing, ", "))
	}
	return c, nil
}

// JWKSURL is where Supabase publishes ES256 signing keys.
func (c Config) JWKSURL() string { return c.SupabaseURL + "/auth/v1/.well-known/jwks.json" }
