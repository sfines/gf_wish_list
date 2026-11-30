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
	"github.com/sfines/gf_wish_list/api/internal/store"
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
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pg, err := store.NewPgStore(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pg.Close()

	api := &httpapi.Server{
		Store:    pg,
		Verifier: auth.NewVerifier(cfg.SupabaseJWTSecret, cfg.JWKSURL()),
		Signer:   &httpapi.SupabaseAuth{BaseURL: cfg.SupabaseURL, AnonKey: cfg.SupabaseAnonKey},
		Log:      log,
	}
	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           api.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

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
