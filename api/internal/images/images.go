// Package images stores uploaded item photos in a private Cloud Storage bucket.
// The API is the only writer. Readers get short-lived V4 signed URLs, and the
// bucket is never public. Signing is keyless: the runtime service account signs
// through the IAM Credentials API, so the service holds no key file.
package images

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"

	"cloud.google.com/go/compute/metadata"
	"cloud.google.com/go/storage"
	"google.golang.org/api/googleapi"
	"google.golang.org/api/iamcredentials/v1"
	"google.golang.org/api/iterator"
	"google.golang.org/api/option"
)

// ErrExists reports that an object already exists at the path. Paths embed a
// random id, so this signals a bug or a collision, never a normal upload.
var ErrExists = errors.New("images: object already exists")

// Store holds the item images. Paths look like items/{itemID}/{random}.{ext}.
type Store interface {
	Put(ctx context.Context, path, contentType string, data []byte) error
	Delete(ctx context.Context, path string) error
	SignedURL(ctx context.Context, path string) (string, error)
	List(ctx context.Context) ([]Object, error)
}

// Object is a stored image and when it was written.
type Object struct {
	Path    string
	Created time.Time
}

// Sweep deletes stored objects that no item references and that are older than
// grace. referenced returns the paths still in use. It returns how many objects
// it deleted; failures are collected and returned together.
func Sweep(ctx context.Context, st Store, referenced func(context.Context) ([]string, error), now time.Time, grace time.Duration) (int, error) {
	refs, err := referenced(ctx)
	if err != nil {
		return 0, fmt.Errorf("images: read referenced paths: %w", err)
	}
	inUse := make(map[string]bool, len(refs))
	for _, p := range refs {
		inUse[p] = true
	}
	objects, err := st.List(ctx)
	if err != nil {
		return 0, fmt.Errorf("images: list objects: %w", err)
	}
	deleted := 0
	var errs []error
	for _, o := range objects {
		if inUse[o.Path] || now.Sub(o.Created) < grace {
			continue
		}
		if err := st.Delete(ctx, o.Path); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", o.Path, err))
			continue
		}
		deleted++
	}
	return deleted, errors.Join(errs...)
}

// Cache caches signed URLs per path. A URL is reused until half its lifetime has
// passed, so each URL served is valid for at least half the lifetime and
// signing calls stay bounded.
type Cache struct {
	inner Store
	ttl   time.Duration
	now   func() time.Time
	mu    sync.Mutex
	urls  map[string]cached
}

type cached struct {
	url     string
	expires time.Time
}

// NewCache wraps inner. now is injectable for tests; nil means time.Now.
func NewCache(inner Store, ttl time.Duration, now func() time.Time) *Cache {
	if now == nil {
		now = time.Now
	}
	return &Cache{inner: inner, ttl: ttl, now: now, urls: map[string]cached{}}
}

// URL returns a signed URL for path, signing again only when the cached one has
// passed half its lifetime.
func (c *Cache) URL(ctx context.Context, path string) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.now()
	if e, ok := c.urls[path]; ok && now.Before(e.expires) {
		return e.url, nil
	}
	u, err := c.inner.SignedURL(ctx, path)
	if err != nil {
		return "", err
	}
	c.urls[path] = cached{url: u, expires: now.Add(c.ttl / 2)}
	return u, nil
}

// Forget drops the cached URL for path. Call it when the object is replaced or
// removed.
func (c *Cache) Forget(path string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.urls, path)
}

// GCS is the Cloud Storage implementation.
type GCS struct {
	client *storage.Client
	bucket string
	sa     string
	iam    *iamcredentials.Service
	ttl    time.Duration
}

// NewGCS connects to bucket with the service's default credentials. The signing
// identity is signingAccount if set, otherwise the runtime service account's
// email from the metadata server.
func NewGCS(ctx context.Context, bucket, signingAccount string, ttl time.Duration) (*GCS, error) {
	client, err := storage.NewClient(ctx)
	if err != nil {
		return nil, fmt.Errorf("images: storage client: %w", err)
	}
	sa := signingAccount
	if sa == "" {
		sa, err = metadata.EmailWithContext(ctx, "default")
		if err != nil {
			_ = client.Close()
			return nil, fmt.Errorf("images: service account email: %w", err)
		}
	}
	iam, err := iamcredentials.NewService(ctx, option.WithScopes(iamcredentials.CloudPlatformScope))
	if err != nil {
		_ = client.Close()
		return nil, fmt.Errorf("images: iam credentials: %w", err)
	}
	return &GCS{client: client, bucket: bucket, sa: sa, iam: iam, ttl: ttl}, nil
}

// Put writes data at path only if nothing is there. It stores the sniffed
// content type, a private cache header, and the SHA-256 as metadata.
func (g *GCS) Put(ctx context.Context, path, contentType string, data []byte) error {
	sum := sha256.Sum256(data)
	obj := g.client.Bucket(g.bucket).Object(path).If(storage.Conditions{DoesNotExist: true})
	w := obj.NewWriter(ctx)
	w.ContentType = contentType
	w.CacheControl = "private, max-age=3600"
	w.Metadata = map[string]string{"sha256": fmt.Sprintf("%x", sum[:])}
	if _, err := w.Write(data); err != nil {
		_ = w.Close()
		return err
	}
	if err := w.Close(); err != nil {
		var gerr *googleapi.Error
		if errors.As(err, &gerr) && gerr.Code == http.StatusPreconditionFailed {
			return ErrExists
		}
		return err
	}
	return nil
}

// Delete removes the object. A missing object is not an error.
func (g *GCS) Delete(ctx context.Context, path string) error {
	err := g.client.Bucket(g.bucket).Object(path).Delete(ctx)
	if errors.Is(err, storage.ErrObjectNotExist) {
		return nil
	}
	return err
}

// SignedURL returns a V4 GET URL for path, valid for the configured lifetime.
func (g *GCS) SignedURL(ctx context.Context, path string) (string, error) {
	return g.client.Bucket(g.bucket).SignedURL(path, &storage.SignedURLOptions{
		Scheme:         storage.SigningSchemeV4,
		Method:         http.MethodGet,
		Expires:        time.Now().Add(g.ttl),
		GoogleAccessID: g.sa,
		SignBytes: func(b []byte) ([]byte, error) {
			resp, err := g.iam.Projects.ServiceAccounts.SignBlob(
				"projects/-/serviceAccounts/"+g.sa,
				&iamcredentials.SignBlobRequest{Payload: base64.StdEncoding.EncodeToString(b)},
			).Context(ctx).Do()
			if err != nil {
				return nil, err
			}
			return base64.StdEncoding.DecodeString(resp.SignedBlob)
		},
	})
}

// List returns every object in the bucket.
func (g *GCS) List(ctx context.Context) ([]Object, error) {
	it := g.client.Bucket(g.bucket).Objects(ctx, nil)
	var out []Object
	for {
		attrs, err := it.Next()
		if errors.Is(err, iterator.Done) {
			return out, nil
		}
		if err != nil {
			return nil, err
		}
		out = append(out, Object{Path: attrs.Name, Created: attrs.Created})
	}
}

// Close releases the Cloud Storage client.
func (g *GCS) Close() error { return g.client.Close() }

// Memory is an in-memory Store for tests and CI. It needs no bucket or
// credentials.
type Memory struct {
	objects map[string]memObject
}

type memObject struct {
	contentType string
	data        []byte
	created     time.Time
}

// NewMemory returns an empty in-memory Store.
func NewMemory() *Memory { return &Memory{objects: map[string]memObject{}} }

// Put stores data at path, failing with ErrExists if the path is taken.
func (m *Memory) Put(_ context.Context, path, contentType string, data []byte) error {
	if _, ok := m.objects[path]; ok {
		return ErrExists
	}
	m.objects[path] = memObject{contentType: contentType, data: append([]byte(nil), data...), created: time.Now()}
	return nil
}

// List returns every stored object.
func (m *Memory) List(context.Context) ([]Object, error) {
	out := make([]Object, 0, len(m.objects))
	for p, o := range m.objects {
		out = append(out, Object{Path: p, Created: o.created})
	}
	return out, nil
}

// Age sets the creation time of path, for sweeper tests.
func (m *Memory) Age(path string, created time.Time) {
	o := m.objects[path]
	o.created = created
	m.objects[path] = o
}

// Delete removes path. Missing objects are not an error.
func (m *Memory) Delete(_ context.Context, path string) error {
	delete(m.objects, path)
	return nil
}

// SignedURL returns a fake URL that names the path.
func (m *Memory) SignedURL(_ context.Context, path string) (string, error) {
	return "memory://" + path, nil
}

// Has reports whether an object exists at path.
func (m *Memory) Has(path string) bool {
	_, ok := m.objects[path]
	return ok
}

// Len reports how many objects are stored.
func (m *Memory) Len() int { return len(m.objects) }
