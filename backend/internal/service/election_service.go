// Package service - election_service.go provides election management operations
// including creation, listing, and voter token registration.
package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"

	"github.com/google/uuid"

	"github.com/votenet/voting-platform/internal/models"
	"github.com/votenet/voting-platform/internal/repository"
)

// ElectionService handles election lifecycle management including creation,
// retrieval, and voter registration.
type ElectionService struct {
	repo *repository.VoteRepository
}

// NewElectionService creates an ElectionService with the provided repository.
func NewElectionService(repo *repository.VoteRepository) *ElectionService {
	return &ElectionService{repo: repo}
}

// ListElections returns all elections in the system.
func (s *ElectionService) ListElections(ctx context.Context) ([]models.Election, error) {
	return s.repo.GetElections(ctx)
}

// GetElection returns a single election by ID.
func (s *ElectionService) GetElection(ctx context.Context, id string) (*models.Election, error) {
	return s.repo.GetElectionByID(ctx, id)
}

// GetCandidates returns all candidates for a given election.
func (s *ElectionService) GetCandidates(ctx context.Context, electionID string) ([]models.Candidate, error) {
	return s.repo.GetCandidates(ctx, electionID)
}

// CreateElection creates a new election with the specified candidates.
func (s *ElectionService) CreateElection(
	ctx context.Context,
	req models.CreateElectionRequest,
) (*models.Election, error) {
	if req.Title == "" {
		return nil, fmt.Errorf("election title is required")
	}
	if len(req.Candidates) < 2 {
		return nil, fmt.Errorf("at least 2 candidates are required")
	}

	return s.repo.CreateElection(ctx, req.Title, req.Description, req.Candidates)
}

// RegisterVoters generates the specified number of voter tokens for an election.
// Each token is a random UUID. The SHA-256 hash of each token is stored in the
// database; the plain-text tokens are returned to the caller for distribution
// to voters.
//
// This design ensures that the server never stores plain-text tokens, so even
// a full database compromise does not reveal voter identities.
func (s *ElectionService) RegisterVoters(
	ctx context.Context,
	electionID string,
	count int,
) (*models.RegisterVotersResponse, error) {
	if count <= 0 {
		return nil, fmt.Errorf("voter count must be positive")
	}
	if count > 100000 {
		return nil, fmt.Errorf("cannot register more than 100,000 voters at once")
	}

	// Verify the election exists.
	_, err := s.repo.GetElectionByID(ctx, electionID)
	if err != nil {
		return nil, err
	}

	tokens := make([]string, count)
	for i := 0; i < count; i++ {
		// Generate a random voter token (UUID v4).
		token := uuid.New().String()
		tokens[i] = token

		// Store only the SHA-256 hash of the token.
		hash := sha256.Sum256([]byte(token))
		tokenHash := hex.EncodeToString(hash[:])

		if regErr := s.repo.RegisterVoter(ctx, electionID, tokenHash); regErr != nil {
			return nil, fmt.Errorf("failed to register voter %d: %w", i, regErr)
		}
	}

	return &models.RegisterVotersResponse{
		ElectionID:  electionID,
		VoterTokens: tokens,
		Count:       count,
	}, nil
}
