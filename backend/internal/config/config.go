// Package config provides environment-driven configuration for the voting platform.
// All settings are loaded from environment variables with sensible defaults suitable
// for local development with Docker Compose.
package config

import (
	"fmt"
	"os"
	"strconv"
	"time"
)

// Config holds all application configuration parameters loaded from environment variables.
type Config struct {
	// ServerPort is the HTTP server listen port (default: 8080).
	ServerPort string

	// DatabaseURL is the PostgreSQL connection string.
	// Format: postgres://user:password@host:port/dbname?sslmode=disable
	DatabaseURL string

	// RedisURL is the Redis connection address (default: localhost:6379).
	RedisURL string

	// MaxDBConns is the maximum number of connections in the pgxpool (default: 50).
	MaxDBConns int32

	// MinDBConns is the minimum number of idle connections maintained by pgxpool (default: 10).
	MinDBConns int32

	// MaxConnLifetime is the maximum duration a connection can be reused (default: 1 hour).
	MaxConnLifetime time.Duration

	// MaxConnIdleTime is the maximum duration a connection can remain idle (default: 30 minutes).
	MaxConnIdleTime time.Duration
}

// Load reads configuration from environment variables, applying defaults where values
// are not specified. Returns an error if required values are missing or malformed.
func Load() (*Config, error) {
	cfg := &Config{
		ServerPort:      getEnvOrDefault("SERVER_PORT", "8080"),
		DatabaseURL:     getEnvOrDefault("DATABASE_URL", "postgres://votenet:votenet@localhost:5432/votenet?sslmode=disable"),
		RedisURL:        getEnvOrDefault("REDIS_URL", "localhost:6379"),
		MaxConnLifetime: 1 * time.Hour,
		MaxConnIdleTime: 30 * time.Minute,
	}

	// Parse integer configuration values with defaults.
	maxConns, err := getEnvOrDefaultInt("MAX_DB_CONNS", 50)
	if err != nil {
		return nil, fmt.Errorf("invalid MAX_DB_CONNS: %w", err)
	}
	cfg.MaxDBConns = int32(maxConns)

	minConns, err := getEnvOrDefaultInt("MIN_DB_CONNS", 10)
	if err != nil {
		return nil, fmt.Errorf("invalid MIN_DB_CONNS: %w", err)
	}
	cfg.MinDBConns = int32(minConns)

	// Parse optional lifetime overrides.
	if v := os.Getenv("MAX_CONN_LIFETIME_SECONDS"); v != "" {
		secs, parseErr := strconv.Atoi(v)
		if parseErr != nil {
			return nil, fmt.Errorf("invalid MAX_CONN_LIFETIME_SECONDS: %w", parseErr)
		}
		cfg.MaxConnLifetime = time.Duration(secs) * time.Second
	}

	// Validate critical constraints.
	if cfg.MinDBConns > cfg.MaxDBConns {
		return nil, fmt.Errorf("MIN_DB_CONNS (%d) cannot exceed MAX_DB_CONNS (%d)", cfg.MinDBConns, cfg.MaxDBConns)
	}

	return cfg, nil
}

// getEnvOrDefault returns the environment variable value or the provided default.
func getEnvOrDefault(key, defaultVal string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return defaultVal
}

// getEnvOrDefaultInt parses an integer environment variable or returns the default.
func getEnvOrDefaultInt(key string, defaultVal int) (int, error) {
	v := os.Getenv(key)
	if v == "" {
		return defaultVal, nil
	}
	return strconv.Atoi(v)
}
