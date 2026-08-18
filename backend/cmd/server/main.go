// Package main is the entry point for the VoteNet 2026 voting platform server.
// It initializes all dependencies (PostgreSQL, Redis, services) and starts
// the HTTP server with graceful shutdown support.
package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/votenet/voting-platform/internal/config"
	"github.com/votenet/voting-platform/internal/database"
	"github.com/votenet/voting-platform/internal/repository"
	"github.com/votenet/voting-platform/internal/service"
	transport "github.com/votenet/voting-platform/internal/transport/http"
)

func main() {
	log.SetFlags(log.LstdFlags | log.Lmicroseconds | log.Lshortfile)
	log.Println("═══════════════════════════════════════════════")
	log.Println("  VoteNet 2026 — Secure Distributed Voting Platform")
	log.Println("═══════════════════════════════════════════════")

	// ── Load Configuration ───────────────────────────────────────────────
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("[FATAL] Failed to load configuration: %v", err)
	}
	log.Printf("[CONFIG] Server port: %s", cfg.ServerPort)
	log.Printf("[CONFIG] Database: %s", maskDSN(cfg.DatabaseURL))
	log.Printf("[CONFIG] Redis: %s", cfg.RedisURL)

	// ── Initialize Context ───────────────────────────────────────────────
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// ── Connect to PostgreSQL ────────────────────────────────────────────
	log.Println("[INIT] Connecting to PostgreSQL...")
	pool, err := database.NewPool(ctx, cfg)
	if err != nil {
		log.Fatalf("[FATAL] Failed to connect to PostgreSQL: %v", err)
	}
	defer pool.Close()
	log.Println("[INIT] PostgreSQL connection pool established")

	// ── Run Database Migrations ──────────────────────────────────────────
	log.Println("[INIT] Running database migrations...")
	if err := database.RunMigrations(ctx, pool); err != nil {
		log.Fatalf("[FATAL] Migration failed: %v", err)
	}
	log.Println("[INIT] Database migrations completed")

	// ── Connect to Redis ─────────────────────────────────────────────────
	log.Println("[INIT] Connecting to Redis...")
	redisClient := redis.NewClient(&redis.Options{
		Addr:         cfg.RedisURL,
		DB:           0,
		DialTimeout:  5 * time.Second,
		ReadTimeout:  3 * time.Second,
		WriteTimeout: 3 * time.Second,
		PoolSize:     20,
		MinIdleConns: 5,
	})

	if pingErr := redisClient.Ping(ctx).Err(); pingErr != nil {
		log.Fatalf("[FATAL] Failed to connect to Redis: %v", pingErr)
	}
	defer redisClient.Close()
	log.Println("[INIT] Redis connection established")

	// ── Wire Dependencies ────────────────────────────────────────────────
	// Repository → Services → SSE Hub → Router
	repo := repository.NewVoteRepository(pool)
	voteSvc := service.NewVoteService(repo, redisClient)
	electionSvc := service.NewElectionService(repo)
	sseHub := transport.NewSSEHub(redisClient)
	router := transport.NewRouter(voteSvc, electionSvc, sseHub)

	// ── Configure HTTP Server ────────────────────────────────────────────
	server := &http.Server{
		Addr:              fmt.Sprintf(":%s", cfg.ServerPort),
		Handler:           router,
		ReadTimeout:       15 * time.Second,
		ReadHeaderTimeout: 5 * time.Second,
		WriteTimeout:      60 * time.Second, // Long timeout for SSE connections.
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    1 << 20, // 1 MB
	}

	// ── Start Server in Background Goroutine ─────────────────────────────
	serverErrors := make(chan error, 1)
	go func() {
		log.Printf("[SERVER] Listening on :%s", cfg.ServerPort)
		serverErrors <- server.ListenAndServe()
	}()

	// ── Graceful Shutdown ────────────────────────────────────────────────
	// Wait for interrupt signal (SIGINT or SIGTERM) or server error.
	shutdown := make(chan os.Signal, 1)
	signal.Notify(shutdown, syscall.SIGINT, syscall.SIGTERM)

	select {
	case err := <-serverErrors:
		log.Fatalf("[FATAL] Server error: %v", err)

	case sig := <-shutdown:
		log.Printf("[SHUTDOWN] Received signal: %v", sig)
		log.Println("[SHUTDOWN] Starting graceful shutdown...")

		// Give in-flight requests 15 seconds to complete.
		shutdownCtx, shutdownCancel := context.WithTimeout(ctx, 15*time.Second)
		defer shutdownCancel()

		if err := server.Shutdown(shutdownCtx); err != nil {
			log.Printf("[SHUTDOWN] Graceful shutdown failed: %v", err)
			if closeErr := server.Close(); closeErr != nil {
				log.Printf("[SHUTDOWN] Forced close error: %v", closeErr)
			}
		}

		log.Println("[SHUTDOWN] Server stopped cleanly")
	}
}

// maskDSN masks the password in a PostgreSQL connection string for safe logging.
func maskDSN(dsn string) string {
	// Simple masking: replace characters between ":" and "@" after "://"
	inPassword := false
	masked := make([]byte, 0, len(dsn))
	colonCount := 0

	for i, b := range []byte(dsn) {
		if b == ':' {
			colonCount++
		}

		// The password is between the second ':' and the '@'.
		if colonCount == 2 && b == ':' {
			inPassword = true
			masked = append(masked, b)
			continue
		}

		if inPassword && b == '@' {
			inPassword = false
			masked = append(masked, []byte("****")...)
			masked = append(masked, b)
			continue
		}

		if inPassword {
			// Skip password characters; they've been replaced by ****.
			_ = i // Suppress unused variable.
			continue
		}

		masked = append(masked, b)
	}

	return string(masked)
}
