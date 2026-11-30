package config

import (
	"strings"
	"testing"
)

func env(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func TestLoad(t *testing.T) {
	c, err := Load(env(map[string]string{
		"DATABASE_URL": "postgres://x", "SUPABASE_URL": "https://p.supabase.co/", "SUPABASE_ANON_KEY": "k",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if c.Port != "8080" {
		t.Errorf("Port = %q, want default 8080", c.Port)
	}
	if c.SupabaseURL != "https://p.supabase.co" || c.JWKSURL() != "https://p.supabase.co/auth/v1/.well-known/jwks.json" {
		t.Errorf("URL handling: %q %q", c.SupabaseURL, c.JWKSURL())
	}
}

func TestLoad_ReportsEveryMissingVariable(t *testing.T) {
	_, err := Load(env(nil))
	if err == nil {
		t.Fatal("want an error")
	}
	for _, want := range []string{"DATABASE_URL", "SUPABASE_ANON_KEY", "SUPABASE_URL"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not mention %s", err, want)
		}
	}
	if strings.Contains(err.Error(), "SUPABASE_JWT_SECRET") {
		t.Error("the JWT secret is optional (ES256-only projects)")
	}
}
