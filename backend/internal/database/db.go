// Package database provides PostgreSQL connection pool management and migration
// execution for the voting platform. It uses pgxpool for high-performance
// connection pooling with configurable bounds.
package database

import (
	"context"
	"embed"
	"fmt"
	"log"
	"sort"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/votenet/voting-platform/internal/config"
)

//go:embed migrations/*.sql
var migrationFS embed.FS

// NewPool creates a configured pgxpool.Pool with the connection parameters
// specified in the config. The pool is validated with a ping before returning.
func NewPool(ctx context.Context, cfg *config.Config) (*pgxpool.Pool, error) {
	poolConfig, err := pgxpool.ParseConfig(cfg.DatabaseURL)
	if err != nil {
		return nil, fmt.Errorf("failed to parse database URL: %w", err)
	}

	// Configure pool bounds for high-throughput vote processing.
	// MaxConns: 50 allows significant parallelism under load.
	// MinConns: 10 keeps warm connections ready to avoid cold-start latency.
	poolConfig.MaxConns = cfg.MaxDBConns
	poolConfig.MinConns = cfg.MinDBConns
	poolConfig.MaxConnLifetime = cfg.MaxConnLifetime
	poolConfig.MaxConnIdleTime = cfg.MaxConnIdleTime

	// HealthCheckPeriod controls how often idle connections are validated.
	poolConfig.HealthCheckPeriod = 30 * time.Second

	pool, err := pgxpool.NewWithConfig(ctx, poolConfig)
	if err != nil {
		return nil, fmt.Errorf("failed to create connection pool: %w", err)
	}

	// Validate connectivity before returning the pool to callers.
	if pingErr := pool.Ping(ctx); pingErr != nil {
		pool.Close()
		return nil, fmt.Errorf("database ping failed: %w", pingErr)
	}

	log.Printf("[DB] Connection pool established: max=%d min=%d lifetime=%s",
		cfg.MaxDBConns, cfg.MinDBConns, cfg.MaxConnLifetime)

	return pool, nil
}

// RunMigrations reads all embedded SQL migration files and executes them
// sequentially against the database. Migrations are sorted by filename to
// ensure deterministic ordering (001_init.sql, 002_xxx.sql, etc.).
func RunMigrations(ctx context.Context, pool *pgxpool.Pool) error {
	entries, err := migrationFS.ReadDir("migrations")
	if err != nil {
		return fmt.Errorf("failed to read migrations directory: %w", err)
	}

	// Sort entries to guarantee execution order.
	sort.Slice(entries, func(i, j int) bool {
		return entries[i].Name() < entries[j].Name()
	})

	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}

		content, readErr := migrationFS.ReadFile("migrations/" + entry.Name())
		if readErr != nil {
			return fmt.Errorf("failed to read migration %s: %w", entry.Name(), readErr)
		}

		log.Printf("[DB] Executing migration: %s", entry.Name())

		if _, execErr := pool.Exec(ctx, string(content)); execErr != nil {
			return fmt.Errorf("migration %s failed: %w", entry.Name(), execErr)
		}

		log.Printf("[DB] Migration %s completed successfully", entry.Name())
	}

	return nil
}
