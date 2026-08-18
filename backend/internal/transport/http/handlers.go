// Package http - handlers.go implements the HTTP request handlers for all
// voting platform API endpoints. Each handler validates input, delegates
// to the appropriate service, and formats the JSON response.
package http

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log"
	"net/http"

	"github.com/votenet/voting-platform/internal/models"
	"github.com/votenet/voting-platform/internal/service"
)

// Handlers holds references to all services needed by the HTTP handlers.
type Handlers struct {
	voteService     *service.VoteService
	electionService *service.ElectionService
	sseHub          *SSEHub
}

// NewHandlers creates a Handlers instance with the provided service dependencies.
func NewHandlers(
	voteSvc *service.VoteService,
	electionSvc *service.ElectionService,
	sseHub *SSEHub,
) *Handlers {
	return &Handlers{
		voteService:     voteSvc,
		electionService: electionSvc,
		sseHub:          sseHub,
	}
}

// ============================================================================
// Election Handlers
// ============================================================================

// HandleListElections returns all elections.
// GET /api/v1/elections
func (h *Handlers) HandleListElections(w http.ResponseWriter, r *http.Request) {
	elections, err := h.electionService.ListElections(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list elections", err)
		return
	}
	writeJSON(w, http.StatusOK, elections)
}

// HandleGetElection returns a single election by ID.
// GET /api/v1/elections/{id}
func (h *Handlers) HandleGetElection(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" {
		writeError(w, http.StatusBadRequest, "election ID is required", nil)
		return
	}

	election, err := h.electionService.GetElection(r.Context(), id)
	if err != nil {
		if errors.Is(err, models.ErrElectionNotFound) {
			writeError(w, http.StatusNotFound, "election not found", err)
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to get election", err)
		return
	}
	writeJSON(w, http.StatusOK, election)
}

// HandleCreateElection creates a new election with candidates.
// POST /api/v1/elections
func (h *Handlers) HandleCreateElection(w http.ResponseWriter, r *http.Request) {
	var req models.CreateElectionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body", err)
		return
	}

	election, err := h.electionService.CreateElection(r.Context(), req)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), err)
		return
	}
	writeJSON(w, http.StatusCreated, election)
}

// HandleRegisterVoters generates and registers voter tokens for an election.
// POST /api/v1/elections/{id}/register-voters
func (h *Handlers) HandleRegisterVoters(w http.ResponseWriter, r *http.Request) {
	electionID := r.PathValue("id")
	if electionID == "" {
		writeError(w, http.StatusBadRequest, "election ID is required", nil)
		return
	}

	var req models.RegisterVotersRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body", err)
		return
	}

	result, err := h.electionService.RegisterVoters(r.Context(), electionID, req.Count)
	if err != nil {
		if errors.Is(err, models.ErrElectionNotFound) {
			writeError(w, http.StatusNotFound, "election not found", err)
			return
		}
		writeError(w, http.StatusBadRequest, err.Error(), err)
		return
	}
	writeJSON(w, http.StatusCreated, result)
}

// HandleGetCandidates returns all candidates for an election.
// GET /api/v1/elections/{id}/candidates
func (h *Handlers) HandleGetCandidates(w http.ResponseWriter, r *http.Request) {
	electionID := r.PathValue("id")
	if electionID == "" {
		writeError(w, http.StatusBadRequest, "election ID is required", nil)
		return
	}

	candidates, err := h.electionService.GetCandidates(r.Context(), electionID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to get candidates", err)
		return
	}
	writeJSON(w, http.StatusOK, candidates)
}

// ============================================================================
// Vote Handlers
// ============================================================================

// HandleCastVote processes a ballot submission.
// POST /api/v1/votes/cast
//
// The voter_token in the request body is hashed with SHA-256 on the server
// before being matched against stored token hashes. This ensures that
// plain-text tokens are never transmitted to the database layer.
func (h *Handlers) HandleCastVote(w http.ResponseWriter, r *http.Request) {
	var rawReq struct {
		ElectionID  string `json:"election_id"`
		VoterToken  string `json:"voter_token"`
		CandidateID string `json:"candidate_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&rawReq); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body", err)
		return
	}

	// Validate required fields.
	if rawReq.ElectionID == "" || rawReq.VoterToken == "" || rawReq.CandidateID == "" {
		writeError(w, http.StatusBadRequest,
			"election_id, voter_token, and candidate_id are all required", nil)
		return
	}

	// Hash the voter token with SHA-256 before passing to the service layer.
	tokenHash := sha256.Sum256([]byte(rawReq.VoterToken))
	tokenHashHex := hex.EncodeToString(tokenHash[:])

	req := models.CastVoteRequest{
		ElectionID:     rawReq.ElectionID,
		VoterTokenHash: tokenHashHex,
		CandidateID:    rawReq.CandidateID,
	}

	result, err := h.voteService.CastVote(r.Context(), req)
	if err != nil {
		switch {
		case errors.Is(err, models.ErrAlreadyVoted):
			writeError(w, http.StatusConflict, "you have already voted in this election", err)
		case errors.Is(err, models.ErrElectionClosed):
			writeError(w, http.StatusForbidden, "this election is closed", err)
		case errors.Is(err, models.ErrInvalidVoter):
			writeError(w, http.StatusUnauthorized, "invalid voter token for this election", err)
		case errors.Is(err, models.ErrCandidateNotFound):
			writeError(w, http.StatusNotFound, "candidate not found in this election", err)
		default:
			writeError(w, http.StatusInternalServerError, "failed to cast vote", err)
		}
		return
	}

	writeJSON(w, http.StatusCreated, result)
}

// HandleVerifyBallot verifies a ballot's Merkle inclusion proof.
// GET /api/v1/votes/verify/{receipt_id}
func (h *Handlers) HandleVerifyBallot(w http.ResponseWriter, r *http.Request) {
	receiptID := r.PathValue("receipt_id")
	if receiptID == "" {
		writeError(w, http.StatusBadRequest, "receipt_id is required", nil)
		return
	}

	result, err := h.voteService.VerifyBallot(r.Context(), receiptID)
	if err != nil {
		if errors.Is(err, models.ErrBallotNotFound) {
			writeError(w, http.StatusNotFound, "ballot receipt not found", err)
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to verify ballot", err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

// HandleGetTally returns the current vote tally for an election.
// GET /api/v1/votes/tally/{election_id}
func (h *Handlers) HandleGetTally(w http.ResponseWriter, r *http.Request) {
	electionID := r.PathValue("election_id")
	if electionID == "" {
		writeError(w, http.StatusBadRequest, "election_id is required", nil)
		return
	}

	tally, err := h.voteService.GetLiveTally(r.Context(), electionID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to get tally", err)
		return
	}
	writeJSON(w, http.StatusOK, tally)
}

// HandleSSETally streams real-time tally updates via Server-Sent Events.
// GET /api/v1/stream/tally/{election_id}
func (h *Handlers) HandleSSETally(w http.ResponseWriter, r *http.Request) {
	electionID := r.PathValue("election_id")
	if electionID == "" {
		writeError(w, http.StatusBadRequest, "election_id is required", nil)
		return
	}

	// This blocks until the client disconnects.
	h.sseHub.Subscribe(w, r, electionID)
}

// HandleHealth returns the service health status.
// GET /health
func (h *Handlers) HandleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, models.HealthResponse{
		Status:   "ok",
		Database: "connected",
		Redis:    "connected",
	})
}

// ============================================================================
// Response Helpers
// ============================================================================

// writeJSON marshals the payload to JSON and writes it with the given status code.
func writeJSON(w http.ResponseWriter, status int, payload interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)

	if err := json.NewEncoder(w).Encode(payload); err != nil {
		log.Printf("[HTTP] Failed to encode JSON response: %v", err)
	}
}

// writeError writes a structured JSON error response and logs the underlying error.
func writeError(w http.ResponseWriter, status int, message string, err error) {
	if err != nil {
		log.Printf("[HTTP] Error %d: %s — %v", status, message, err)
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)

	resp := models.ErrorResponse{
		Error:   http.StatusText(status),
		Code:    status,
		Message: message,
	}

	if encErr := json.NewEncoder(w).Encode(resp); encErr != nil {
		log.Printf("[HTTP] Failed to encode error response: %v", encErr)
	}
}
