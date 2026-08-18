// Package http - router.go configures the HTTP route table using Go 1.22+
// enhanced ServeMux pattern routing. All routes are organized under the
// /api/v1/ prefix with proper HTTP method constraints.
package http

import (
	"net/http"

	"github.com/rs/cors"

	"github.com/votenet/voting-platform/internal/service"
)

// NewRouter creates and configures the HTTP router with all API routes,
// middleware chain, and CORS policy.
func NewRouter(
	voteSvc *service.VoteService,
	electionSvc *service.ElectionService,
	sseHub *SSEHub,
) http.Handler {
	handlers := NewHandlers(voteSvc, electionSvc, sseHub)

	mux := http.NewServeMux()

	// ── Health Check ─────────────────────────────────────────────────────
	mux.HandleFunc("GET /health", handlers.HandleHealth)

	// ── Election Routes ──────────────────────────────────────────────────
	mux.HandleFunc("GET /api/v1/elections", handlers.HandleListElections)
	mux.HandleFunc("GET /api/v1/elections/{id}", handlers.HandleGetElection)
	mux.HandleFunc("POST /api/v1/elections", handlers.HandleCreateElection)
	mux.HandleFunc("POST /api/v1/elections/{id}/register-voters", handlers.HandleRegisterVoters)
	mux.HandleFunc("GET /api/v1/elections/{id}/candidates", handlers.HandleGetCandidates)

	// ── Vote Routes ──────────────────────────────────────────────────────
	mux.HandleFunc("POST /api/v1/votes/cast", handlers.HandleCastVote)
	mux.HandleFunc("GET /api/v1/votes/verify/{receipt_id}", handlers.HandleVerifyBallot)
	mux.HandleFunc("GET /api/v1/votes/tally/{election_id}", handlers.HandleGetTally)

	// ── SSE Streaming ────────────────────────────────────────────────────
	mux.HandleFunc("GET /api/v1/stream/tally/{election_id}", handlers.HandleSSETally)

	// ── Rate Limiter ─────────────────────────────────────────────────────
	// 100 requests/second per IP with burst capacity of 200.
	limiter := NewRateLimiter(100, 200)

	// ── Middleware Chain ─────────────────────────────────────────────────
	// Applied in reverse order: RequestID → Recovery → Logging → RateLimit → CORS → Handler
	var handler http.Handler = mux
	handler = RateLimitMiddleware(limiter)(handler)
	handler = LoggingMiddleware(handler)
	handler = RecoveryMiddleware(handler)
	handler = RequestIDMiddleware(handler)

	// ── CORS Configuration ───────────────────────────────────────────────
	// Permissive CORS for development. In production, restrict AllowedOrigins.
	corsHandler := cors.New(cors.Options{
		AllowedOrigins:   []string{"http://localhost:3000", "http://frontend:3000", "*"},
		AllowedMethods:   []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Content-Type", "Authorization", "X-Request-ID"},
		ExposedHeaders:   []string{"X-Request-ID"},
		AllowCredentials: true,
		MaxAge:           86400, // 24 hours preflight cache.
	})

	return corsHandler.Handler(handler)
}
