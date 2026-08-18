// Package models defines all domain entities, request/response types, and
// sentinel errors for the voting platform.
package models

import (
	"errors"
	"time"
)

// ============================================================================
// Sentinel Errors — used for typed error matching in handlers.
// ============================================================================

// ErrAlreadyVoted is returned when a voter attempts to cast a second ballot
// in the same election. The SERIALIZABLE transaction guarantees this check
// is race-free.
var ErrAlreadyVoted = errors.New("voter has already cast a ballot in this election")

// ErrElectionClosed is returned when a vote is attempted on a closed election.
var ErrElectionClosed = errors.New("election is closed and no longer accepting ballots")

// ErrInvalidVoter is returned when the provided voter token hash does not match
// any registered voter for the target election.
var ErrInvalidVoter = errors.New("voter token is not registered for this election")

// ErrElectionNotFound is returned when the specified election ID does not exist.
var ErrElectionNotFound = errors.New("election not found")

// ErrCandidateNotFound is returned when the specified candidate ID does not exist.
var ErrCandidateNotFound = errors.New("candidate not found")

// ErrBallotNotFound is returned when the specified receipt ID does not match any ballot.
var ErrBallotNotFound = errors.New("ballot receipt not found")

// ============================================================================
// Domain Entities
// ============================================================================

// Election represents a single voting event with a title, description, and status.
type Election struct {
	ID          string    `json:"id"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	Status      string    `json:"status"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// Candidate represents a contestant within an election.
type Candidate struct {
	ID          string    `json:"id"`
	ElectionID  string    `json:"election_id"`
	Name        string    `json:"name"`
	Party       string    `json:"party"`
	Description string    `json:"description"`
	VoteCount   int       `json:"vote_count"`
	CreatedAt   time.Time `json:"created_at"`
}

// Voter represents a registered voter token for a specific election.
type Voter struct {
	ID             string     `json:"id"`
	VoterTokenHash string     `json:"voter_token_hash"`
	ElectionID     string     `json:"election_id"`
	HasVoted       bool       `json:"has_voted"`
	VotedAt        *time.Time `json:"voted_at,omitempty"`
	CreatedAt      time.Time  `json:"created_at"`
}

// Ballot represents an immutable cryptographic record of a cast vote.
type Ballot struct {
	ID          string    `json:"id"`
	ElectionID  string    `json:"election_id"`
	CandidateID string    `json:"candidate_id"`
	VoterID     string    `json:"voter_id"`
	ReceiptID   string    `json:"receipt_id"`
	BallotHash  string    `json:"ballot_hash"`
	LeafIndex   int       `json:"leaf_index"`
	MerkleRoot  string    `json:"merkle_root"`
	CreatedAt   time.Time `json:"created_at"`
}

// ============================================================================
// Request / Response Types
// ============================================================================

// CastVoteRequest is the client payload for casting a ballot.
type CastVoteRequest struct {
	ElectionID     string `json:"election_id"`
	VoterTokenHash string `json:"voter_token_hash"`
	CandidateID    string `json:"candidate_id"`
}

// CastVoteResponse is returned after a successful ballot submission.
// It contains the cryptographic receipt that the voter can use for verification.
type CastVoteResponse struct {
	ReceiptID  string `json:"receipt_id"`
	BallotHash string `json:"ballot_hash"`
	MerkleRoot string `json:"merkle_root"`
	LeafIndex  int    `json:"leaf_index"`
	CastAt     string `json:"cast_at"`
}

// TallyUpdate is the Server-Sent Event payload broadcasted to clients
// whenever a new vote is registered. Contains the full tally snapshot.
type TallyUpdate struct {
	ElectionID string           `json:"election_id"`
	Candidates []CandidateTally `json:"candidates"`
	TotalVotes int              `json:"total_votes"`
	Timestamp  string           `json:"timestamp"`
}

// CandidateTally is a single candidate's vote count within a TallyUpdate.
type CandidateTally struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Party     string `json:"party"`
	VoteCount int    `json:"vote_count"`
}

// MerkleProofResponse is returned by the verification endpoint.
// It contains the Merkle inclusion proof for a specific ballot.
type MerkleProofResponse struct {
	ReceiptID  string   `json:"receipt_id"`
	BallotHash string   `json:"ballot_hash"`
	LeafIndex  int      `json:"leaf_index"`
	MerkleRoot string   `json:"merkle_root"`
	Siblings   []string `json:"siblings"`
	Directions []int    `json:"directions"`
	Verified   bool     `json:"verified"`
}

// CreateElectionRequest is the admin payload for creating a new election.
type CreateElectionRequest struct {
	Title       string             `json:"title"`
	Description string             `json:"description"`
	Candidates  []CandidateInput   `json:"candidates"`
}

// CandidateInput is a candidate entry within a CreateElectionRequest.
type CandidateInput struct {
	Name        string `json:"name"`
	Party       string `json:"party"`
	Description string `json:"description"`
}

// RegisterVotersRequest is the admin payload for registering voter tokens.
type RegisterVotersRequest struct {
	Count int `json:"count"`
}

// RegisterVotersResponse returns the generated plain-text voter tokens.
// These tokens are distributed to voters; only their SHA-256 hashes are stored.
type RegisterVotersResponse struct {
	ElectionID  string   `json:"election_id"`
	VoterTokens []string `json:"voter_tokens"`
	Count       int      `json:"count"`
}

// ErrorResponse is the standard error payload returned by all endpoints.
type ErrorResponse struct {
	Error   string `json:"error"`
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// HealthResponse is returned by the /health endpoint.
type HealthResponse struct {
	Status   string `json:"status"`
	Database string `json:"database"`
	Redis    string `json:"redis"`
}
