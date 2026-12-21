package images

import (
	"context"
	"errors"
	"testing"
	"time"
)

type countingSigner struct{ calls int }

func (c *countingSigner) Put(context.Context, string, string, []byte) error { return nil }
func (c *countingSigner) Delete(context.Context, string) error              { return nil }
func (c *countingSigner) SignedURL(_ context.Context, path string) (string, error) {
	c.calls++
	return "signed:" + path, nil
}
func (c *countingSigner) List(context.Context) ([]Object, error) { return nil, nil }

func TestSweepDeletesOnlyOldUnreferenced(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC)
	m := NewMemory()
	for _, p := range []string{"items/a/old-orphan.jpg", "items/a/old-used.jpg", "items/b/new-orphan.jpg"} {
		if err := m.Put(ctx, p, "image/jpeg", []byte("x")); err != nil {
			t.Fatal(err)
		}
	}
	m.Age("items/a/old-orphan.jpg", now.Add(-48*time.Hour))
	m.Age("items/a/old-used.jpg", now.Add(-48*time.Hour))
	m.Age("items/b/new-orphan.jpg", now.Add(-time.Hour))

	refs := func(context.Context) ([]string, error) { return []string{"items/a/old-used.jpg"}, nil }
	n, err := Sweep(ctx, m, refs, now, 24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 || m.Has("items/a/old-orphan.jpg") {
		t.Fatalf("deleted %d, orphan present=%v; want 1 and absent", n, m.Has("items/a/old-orphan.jpg"))
	}
	if !m.Has("items/a/old-used.jpg") || !m.Has("items/b/new-orphan.jpg") {
		t.Fatal("sweeper removed a referenced or in-grace object")
	}
}

func TestSweepStopsWhenReferencesUnreadable(t *testing.T) {
	m := NewMemory()
	_ = m.Put(context.Background(), "items/a/x.jpg", "image/jpeg", []byte("x"))
	m.Age("items/a/x.jpg", time.Now().Add(-48*time.Hour))
	refs := func(context.Context) ([]string, error) { return nil, errors.New("db down") }
	if _, err := Sweep(context.Background(), m, refs, time.Now(), time.Hour); err == nil {
		t.Fatal("want error")
	}
	if !m.Has("items/a/x.jpg") {
		t.Fatal("sweeper deleted without knowing what is referenced")
	}
}

func TestCacheReusesURLUntilHalfLifetime(t *testing.T) {
	now := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	inner := &countingSigner{}
	c := NewCache(inner, 15*time.Minute, clock)

	for i := 0; i < 3; i++ {
		if _, err := c.URL(context.Background(), "items/a/x.jpg"); err != nil {
			t.Fatal(err)
		}
	}
	if inner.calls != 1 {
		t.Fatalf("signed %d times within half lifetime, want 1", inner.calls)
	}

	now = now.Add(7*time.Minute + 29*time.Second)
	if _, err := c.URL(context.Background(), "items/a/x.jpg"); err != nil {
		t.Fatal(err)
	}
	if inner.calls != 1 {
		t.Fatalf("re-signed before half lifetime: %d calls", inner.calls)
	}

	now = now.Add(2 * time.Second)
	if _, err := c.URL(context.Background(), "items/a/x.jpg"); err != nil {
		t.Fatal(err)
	}
	if inner.calls != 2 {
		t.Fatalf("did not re-sign after half lifetime: %d calls", inner.calls)
	}
}

func TestCacheForgetResigns(t *testing.T) {
	inner := &countingSigner{}
	c := NewCache(inner, time.Hour, nil)
	_, _ = c.URL(context.Background(), "p")
	c.Forget("p")
	_, _ = c.URL(context.Background(), "p")
	if inner.calls != 2 {
		t.Fatalf("calls = %d, want 2 after Forget", inner.calls)
	}
}

func TestMemoryPutRefusesExisting(t *testing.T) {
	m := NewMemory()
	ctx := context.Background()
	if err := m.Put(ctx, "items/a/x.png", "image/png", []byte("one")); err != nil {
		t.Fatal(err)
	}
	if err := m.Put(ctx, "items/a/x.png", "image/png", []byte("two")); !errors.Is(err, ErrExists) {
		t.Fatalf("second Put error = %v, want ErrExists", err)
	}
	if err := m.Delete(ctx, "items/a/x.png"); err != nil {
		t.Fatal(err)
	}
	if err := m.Delete(ctx, "items/a/x.png"); err != nil {
		t.Fatalf("deleting a missing object failed: %v", err)
	}
	if m.Has("items/a/x.png") {
		t.Fatal("object still present after Delete")
	}
}
