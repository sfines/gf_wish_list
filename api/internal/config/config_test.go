package config

import (
	"strings"
	"testing"
)

func env(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func TestLoad(t *testing.T) {
	c, err := Load(env(map[string]string{"SUPABASE_URL": "https://p.supabase.co/", "SUPABASE_ANON_KEY": "k"}))
	if err != nil {
		t.Fatal(err)
	}
	if c.Port != "8080" || c.SupabaseURL != "https://p.supabase.co" || c.SupabaseAnonKey != "k" {
		t.Fatalf("config = %+v", c)
	}
	c, err = Load(env(map[string]string{"PORT": "9000", "SUPABASE_URL": "http://x", "SUPABASE_ANON_KEY": "k"}))
	if err != nil || c.Port != "9000" {
		t.Fatalf("PORT not honored: %+v %v", c, err)
	}
}

func TestLoad_ReportsEveryMissingVariable(t *testing.T) {
	_, err := Load(env(nil))
	if err == nil {
		t.Fatal("want an error")
	}
	for _, want := range []string{"SUPABASE_ANON_KEY", "SUPABASE_URL"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not mention %s", err, want)
		}
	}
}

func TestLoad_GCSBucketIsOptional(t *testing.T) {
	base := map[string]string{"SUPABASE_URL": "http://x", "SUPABASE_ANON_KEY": "k"}
	c, err := Load(env(base))
	if err != nil || c.GCSBucket != "" {
		t.Fatalf("without GCS_BUCKET: %+v %v", c, err)
	}
	base["GCS_BUCKET"] = " gf_wish_image_test_bkt "
	c, err = Load(env(base))
	if err != nil || c.GCSBucket != "gf_wish_image_test_bkt" {
		t.Fatalf("GCS_BUCKET not read: %+v %v", c, err)
	}
	base["GCS_SIGNING_SERVICE_ACCOUNT"] = " wishlist-runtime@example.iam.gserviceaccount.com "
	c, err = Load(env(base))
	if err != nil || c.GCSSigningAccount != "wishlist-runtime@example.iam.gserviceaccount.com" {
		t.Fatalf("GCS_SIGNING_SERVICE_ACCOUNT not read: %+v %v", c, err)
	}
}

// The service must never be configured with anything that bypasses row-level
// security. These names are not read, so setting them has no effect.
func TestLoad_IgnoresPrivilegedCredentials(t *testing.T) {
	c, err := Load(env(map[string]string{
		"SUPABASE_URL": "http://x", "SUPABASE_ANON_KEY": "anon",
		"SUPABASE_SERVICE_ROLE_KEY": "bypass", "SUPABASE_SECRET_KEY": "bypass", "DATABASE_URL": "postgres://x",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if got := c.SupabaseAnonKey; got != "anon" {
		t.Fatalf("key = %q", got)
	}
}
