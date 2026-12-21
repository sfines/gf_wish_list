// Command server is the Wishlist HTTP API.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/sfines/gf_wish_list/api/internal/auth"
	"github.com/sfines/gf_wish_list/api/internal/config"
	"github.com/sfines/gf_wish_list/api/internal/httpapi"
	"github.com/sfines/gf_wish_list/api/internal/images"
	"github.com/sfines/gf_wish_list/api/internal/store"
	"github.com/sfines/gf_wish_list/api/internal/supa"
)

// signedURLTTL is how long a signed image URL is valid. Clients never store it.
const signedURLTTL = 15 * time.Minute

// Stamped at build time: -ldflags "-X main.version=... -X main.commit=..." (see
// the Dockerfile). Without it a build reports "dev" / "unknown".
var (
	version = "dev"
	commit  = "unknown"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	if err := run(log); err != nil {
		log.Error("fatal", "error", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		return err
	}

	// One Supabase client, holding only the public key, serves everything: it
	// verifies tokens and registers users (Auth) and queries the database
	// (PostgREST) as whichever user a request carries.
	client, err := supa.New(cfg.SupabaseURL, cfg.SupabaseAnonKey)
	if err != nil {
		return err
	}
	api := &httpapi.Server{
		Store:    store.NewPostgrest(client.Database()),
		Verifier: auth.New(client.Auth()),
		Signer:   auth.New(client.Auth()),
		Log:      log,
		Build:    httpapi.Build{Version: version, Commit: commit},
	}
	if cfg.GCSBucket != "" {
		gcs, err := images.NewGCS(context.Background(), cfg.GCSBucket, cfg.GCSSigningAccount, signedURLTTL)
		if err != nil {
			return err
		}
		defer gcs.Close()
		api.Images = gcs
		api.Signed = images.NewCache(gcs, signedURLTTL, nil)
	}

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           api.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	errc := make(chan error, 1)
	go func() { errc <- srv.ListenAndServe() }()
	log.Info("listening", "addr", srv.Addr)

	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
		log.Info("shutting down")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil && !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	}
}
