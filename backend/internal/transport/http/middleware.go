// Package http provides the HTTP transport layer for the voting platform,
// including request routing, handlers, SSE streaming, and middleware.
//
// middleware.go implements cross-cutting concerns applied to all routes:
// request logging, panic recovery, request ID injection, and rate limiting.
package http

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/google/uuid"
)

// contextKey is an unexported type used for context value keys to avoid collisions.
type contextKey string

// requestIDKey is the context key for the request ID.
const requestIDKey contextKey = "request_id"

// LoggingMiddleware logs every HTTP request with method, path, status code,
// and duration. Uses a custom ResponseWriter wrapper to capture the status code.
func LoggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()

		// Wrap the ResponseWriter to capture the status code.
		wrapped := &statusResponseWriter{ResponseWriter: w, statusCode: http.StatusOK}

		next.ServeHTTP(wrapped, r)

		duration := time.Since(start)
		reqID := r.Context().Value(requestIDKey)

		log.Printf("[HTTP] %s %s → %d (%s) [req_id=%v]",
			r.Method, r.URL.Path, wrapped.statusCode, duration.Round(time.Microsecond), reqID)
	})
}

// RecoveryMiddleware catches panics in downstream handlers and converts them
// to 500 Internal Server Error responses, preventing the server from crashing.
func RecoveryMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				reqID := r.Context().Value(requestIDKey)
				log.Printf("[PANIC] Recovered from panic in %s %s: %v [req_id=%v]",
					r.Method, r.URL.Path, rec, reqID)
				http.Error(w, `{"error":"internal server error","code":500}`,
					http.StatusInternalServerError)
			}
		}()
		next.ServeHTTP(wrapped(w), r)
	})
}

// wrapped ensures the ResponseWriter is properly initialized.
// This is a helper to avoid nil dereferences in the recovery middleware.
func wrapped(w http.ResponseWriter) http.ResponseWriter {
	return w
}

// RequestIDMiddleware injects a unique request ID into each request context
// and sets it as the X-Request-ID response header. If the client sends an
// X-Request-ID header, it is reused for traceability.
func RequestIDMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reqID := r.Header.Get("X-Request-ID")
		if reqID == "" {
			reqID = uuid.New().String()
		}

		w.Header().Set("X-Request-ID", reqID)

		ctx := context.WithValue(r.Context(), requestIDKey, reqID)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// RateLimiter implements a simple token bucket rate limiter per client IP.
// It tracks the last request time and a token count per IP address, allowing
// burst traffic up to the bucket size while maintaining a steady-state rate.
type RateLimiter struct {
	mu       sync.Mutex
	clients  map[string]*clientBucket
	rate     float64 // tokens per second
	burst    int     // max tokens (bucket size)
	cleanup  time.Duration
}

// clientBucket tracks the token state for a single client IP.
type clientBucket struct {
	tokens   float64
	lastSeen time.Time
}

// NewRateLimiter creates a rate limiter that allows 'rate' requests per second
// with a burst capacity of 'burst' requests.
func NewRateLimiter(rate float64, burst int) *RateLimiter {
	rl := &RateLimiter{
		clients: make(map[string]*clientBucket),
		rate:    rate,
		burst:   burst,
		cleanup: 5 * time.Minute,
	}

	// Background goroutine to clean up stale client entries.
	go rl.cleanupLoop()

	return rl
}

// Allow checks whether a request from the given IP should be permitted.
func (rl *RateLimiter) Allow(ip string) bool {
	rl.mu.Lock()
	defer rl.mu.Unlock()

	now := time.Now()
	bucket, exists := rl.clients[ip]

	if !exists {
		rl.clients[ip] = &clientBucket{
			tokens:   float64(rl.burst) - 1,
			lastSeen: now,
		}
		return true
	}

	// Replenish tokens based on elapsed time.
	elapsed := now.Sub(bucket.lastSeen).Seconds()
	bucket.tokens += elapsed * rl.rate
	if bucket.tokens > float64(rl.burst) {
		bucket.tokens = float64(rl.burst)
	}
	bucket.lastSeen = now

	if bucket.tokens >= 1 {
		bucket.tokens--
		return true
	}

	return false
}

// cleanupLoop periodically removes stale client entries to prevent memory leaks.
func (rl *RateLimiter) cleanupLoop() {
	ticker := time.NewTicker(rl.cleanup)
	defer ticker.Stop()

	for range ticker.C {
		rl.mu.Lock()
		cutoff := time.Now().Add(-rl.cleanup)
		for ip, bucket := range rl.clients {
			if bucket.lastSeen.Before(cutoff) {
				delete(rl.clients, ip)
			}
		}
		rl.mu.Unlock()
	}
}

// RateLimitMiddleware applies rate limiting to the wrapped handler.
// Returns 429 Too Many Requests when the client exceeds the allowed rate.
func RateLimitMiddleware(limiter *RateLimiter) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ip := r.RemoteAddr
			// Use X-Forwarded-For if behind a reverse proxy.
			if forwarded := r.Header.Get("X-Forwarded-For"); forwarded != "" {
				ip = forwarded
			}

			if !limiter.Allow(ip) {
				w.Header().Set("Content-Type", "application/json")
				w.Header().Set("Retry-After", "1")
				w.WriteHeader(http.StatusTooManyRequests)
				fmt.Fprint(w, `{"error":"rate limit exceeded","code":429,"message":"too many requests, please retry after 1 second"}`)
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

// statusResponseWriter wraps http.ResponseWriter to capture the status code
// for logging purposes.
type statusResponseWriter struct {
	http.ResponseWriter
	statusCode int
}

// WriteHeader captures the status code before delegating to the underlying writer.
func (w *statusResponseWriter) WriteHeader(code int) {
	w.statusCode = code
	w.ResponseWriter.WriteHeader(code)
}
