// Package service implements the business logic layer for the voting platform.
// It orchestrates between the repository (data access), Merkle tree engine
// (cryptographic audit), and Redis (real-time streaming).
package service

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/votenet/voting-platform/internal/merkle"
	"github.com/votenet/voting-platform/internal/models"
	"github.com/votenet/voting-platform/internal/repository"
)

// VoteService handles ballot casting, tally retrieval, and cryptographic
// verification workflows.
type VoteService struct {
	repo  *repository.VoteRepository
	redis *redis.Client
}

// NewVoteService creates a VoteService with the provided dependencies.
func NewVoteService(repo *repository.VoteRepository, redisClient *redis.Client) *VoteService {
	return &VoteService{
		repo:  repo,
		redis: redisClient,
	}
}

// CastVote orchestrates the complete ballot-casting workflow:
//  1. Delegates to the repository's SERIALIZABLE transaction.
//  2. Publishes a real-time tally update to Redis Pub/Sub.
//  3. Returns the cryptographic ballot receipt to the caller.
func (s *VoteService) CastVote(ctx context.Context, req models.CastVoteRequest) (*models.CastVoteResponse, error) {
	// Execute the atomic vote-casting transaction.
	ballot, err := s.repo.CastVoteAtomic(ctx, req.ElectionID, req.VoterTokenHash, req.CandidateID)
	if err != nil {
		return nil, err
	}

	// Fetch the updated tally and broadcast via Redis Pub/Sub.
	// This is fire-and-forget; a broadcast failure should not fail the vote.
	go s.publishTallyUpdate(context.Background(), req.ElectionID)

	// Build the voter's cryptographic receipt.
	response := &models.CastVoteResponse{
		ReceiptID:  ballot.ReceiptID,
		BallotHash: ballot.BallotHash,
		LeafIndex:  ballot.LeafIndex,
		MerkleRoot: "", // Will be computed on-demand during verification.
		CastAt:     ballot.CreatedAt.Format(time.RFC3339),
	}

	return response, nil
}

// VerifyBallot verifies that a ballot's hash is included in the Merkle tree
// for its election. It reconstructs the full tree from all ballot hashes,
// generates an inclusion proof, and verifies it against the root.
func (s *VoteService) VerifyBallot(ctx context.Context, receiptID string) (*models.MerkleProofResponse, error) {
	// Fetch the ballot by receipt ID.
	ballot, err := s.repo.GetBallotByReceiptID(ctx, receiptID)
	if err != nil {
		return nil, err
	}

	// Fetch all ballot hashes for this election to reconstruct the Merkle tree.
	hashStrings, err := s.repo.GetAllBallotHashes(ctx, ballot.ElectionID)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch ballot hashes: %w", err)
	}

	if len(hashStrings) == 0 {
		return nil, fmt.Errorf("no ballots found for election %s", ballot.ElectionID)
	}

	// Convert hex-encoded hash strings to byte slices.
	leafHashes := make([][]byte, len(hashStrings))
	for i, h := range hashStrings {
		decoded, decErr := hex.DecodeString(h)
		if decErr != nil {
			return nil, fmt.Errorf("invalid ballot hash at index %d: %w", i, decErr)
		}
		leafHashes[i] = decoded
	}

	// Build the Merkle tree from the stored ballot hashes.
	tree, err := merkle.NewTreeFromHashes(leafHashes)
	if err != nil {
		return nil, fmt.Errorf("failed to build Merkle tree: %w", err)
	}

	// Generate the inclusion proof for this ballot's leaf.
	proof, err := tree.GetProof(ballot.LeafIndex)
	if err != nil {
		return nil, fmt.Errorf("failed to generate Merkle proof: %w", err)
	}

	// Decode the ballot's hash for verification.
	ballotHashBytes, err := hex.DecodeString(ballot.BallotHash)
	if err != nil {
		return nil, fmt.Errorf("invalid ballot hash: %w", err)
	}

	// Verify the proof against the tree root.
	verified := merkle.VerifyProof(ballotHashBytes, proof, tree.Root)

	// Convert sibling hashes to hex strings for the response.
	siblingHexes := make([]string, len(proof.Siblings))
	for i, sib := range proof.Siblings {
		siblingHexes[i] = hex.EncodeToString(sib)
	}

	return &models.MerkleProofResponse{
		ReceiptID:  ballot.ReceiptID,
		BallotHash: ballot.BallotHash,
		LeafIndex:  ballot.LeafIndex,
		MerkleRoot: hex.EncodeToString(tree.Root),
		Siblings:   siblingHexes,
		Directions: proof.Directions,
		Verified:   verified,
	}, nil
}

// GetLiveTally returns the current vote counts for all candidates in an election.
func (s *VoteService) GetLiveTally(ctx context.Context, electionID string) (*models.TallyUpdate, error) {
	tallies, total, err := s.repo.GetTallyCounts(ctx, electionID)
	if err != nil {
		return nil, err
	}

	return &models.TallyUpdate{
		ElectionID: electionID,
		Candidates: tallies,
		TotalVotes: total,
		Timestamp:  time.Now().UTC().Format(time.RFC3339),
	}, nil
}

// publishTallyUpdate fetches the latest tally and publishes it to the Redis
// Pub/Sub channel for real-time SSE distribution. This runs asynchronously
// after a successful vote.
func (s *VoteService) publishTallyUpdate(ctx context.Context, electionID string) {
	tally, err := s.GetLiveTally(ctx, electionID)
	if err != nil {
		log.Printf("[SERVICE] Failed to fetch tally for broadcast: %v", err)
		return
	}

	data, err := json.Marshal(tally)
	if err != nil {
		log.Printf("[SERVICE] Failed to marshal tally update: %v", err)
		return
	}

	channel := fmt.Sprintf("tally:%s", electionID)
	if pubErr := s.redis.Publish(ctx, channel, string(data)).Err(); pubErr != nil {
		log.Printf("[SERVICE] Failed to publish tally to Redis channel %s: %v", channel, pubErr)
	}
}
