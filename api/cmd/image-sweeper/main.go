// Command image-sweeper deletes item images that no item references any more.
// It runs as a scheduled Cloud Run job. It reads the referenced paths through
// the image_sweeper database role, which can run only referenced_image_paths(),
// and it removes objects older than the grace period.
package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

	"github.com/sfines/gf_wish_list/api/internal/images"
)

// gracePeriod protects an upload in progress: its object exists before the item
// row points at it.
const gracePeriod = 24 * time.Hour

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	if err := run(log); err != nil {
		log.Error("sweep failed", "error", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	dsn := os.Getenv("SWEEPER_DATABASE_URL")
	bucket := os.Getenv("GCS_BUCKET")
	if dsn == "" || bucket == "" {
		return errors.New("SWEEPER_DATABASE_URL and GCS_BUCKET are required")
	}
	ctx := context.Background()

	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return fmt.Errorf("open database: %w", err)
	}
	defer db.Close()

	store, err := images.NewGCS(ctx, bucket, "", 0)
	if err != nil {
		return err
	}
	defer store.Close()

	deleted, err := images.Sweep(ctx, store, func(ctx context.Context) ([]string, error) {
		return referencedPaths(ctx, db)
	}, time.Now(), gracePeriod)
	log.Info("sweep finished", "deleted", deleted)
	return err
}

func referencedPaths(ctx context.Context, db *sql.DB) ([]string, error) {
	rows, err := db.QueryContext(ctx, "select path from referenced_image_paths() as path")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var paths []string
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			return nil, err
		}
		paths = append(paths, p)
	}
	return paths, rows.Err()
}
