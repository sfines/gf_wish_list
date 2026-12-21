// Package config reads the service configuration from the environment.
package config

import (
	"fmt"
	"sort"
	"strings"
)

// Config is the service configuration. The service talks to Supabase only over
// its public HTTPS APIs, so the one credential it holds is the project's
// public (anon or publishable) key. It never holds the secret/service-role key,
// the database password or the JWT secret: row-level security applies to every
// request because nothing here can bypass it.
type Config struct {
	Port            string
	SupabaseURL     string
	SupabaseAnonKey string
	// GCSBucket names the private bucket for item images. It is optional: when
	// empty, image uploads answer 503 and everything else works.
	GCSBucket string
	// GCSSigningAccount names the service account that signs image URLs. Empty
	// means the runtime's own account, read from the metadata server. Set it only
	// for runs outside Cloud Run.
	GCSSigningAccount string
}

// Load reads and validates the environment through getenv.
func Load(getenv func(string) string) (Config, error) {
	c := Config{
		Port:              getenv("PORT"),
		SupabaseURL:       strings.TrimRight(getenv("SUPABASE_URL"), "/"),
		SupabaseAnonKey:   getenv("SUPABASE_ANON_KEY"),
		GCSBucket:         strings.TrimSpace(getenv("GCS_BUCKET")),
		GCSSigningAccount: strings.TrimSpace(getenv("GCS_SIGNING_SERVICE_ACCOUNT")),
	}
	if c.Port == "" {
		c.Port = "8080"
	}
	var missing []string
	for name, v := range map[string]string{"SUPABASE_URL": c.SupabaseURL, "SUPABASE_ANON_KEY": c.SupabaseAnonKey} {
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
