// Package repository implements the data access layer for the voting platform.
// All vote-casting operations use PostgreSQL SERIALIZABLE isolation to prevent
// double-voting anomalies under concurrent write loads.
//
// The CastVoteAtomic function is the most critical code path in the system.
// It performs an atomic check-and-update inside a SERIALIZABLE transaction,
// ensuring that even under extreme concurrency, a voter token can only
// produce one successful ballot per election.
package repository

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"math/rand/v2"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/votenet/voting-platform/internal/models"
)

// maxSerializationRetries is the maximum number of times a SERIALIZABLE
// transaction will be retried after a serialization failure (PostgreSQL
// error code 40001). Exponential backoff is applied between retries.
const maxSerializationRetries = 3

// VoteRepository provides data access operations for the voting platform.
type VoteRepository struct {
	pool *pgxpool.Pool
}

// NewVoteRepository creates a new VoteRepository backed by the provided
// connection pool.
func NewVoteRepository(pool *pgxpool.Pool) *VoteRepository {
	return &VoteRepository{pool: pool}
}

// CastVoteAtomic executes the entire ballot-casting workflow inside a
// PostgreSQL SERIALIZABLE transaction. This is the core concurrency-safe
// operation that prevents double-voting.
//
// Steps:
//  1. Verify the election is active.
//  2. Atomically flip the voter's has_voted flag from FALSE to TRUE.
//     If 0 rows are updated, the voter has already voted → return ErrAlreadyVoted.
//  3. Increment the candidate's vote_count atomically.
//  4. Compute a SHA-256 ballot hash from the vote parameters.
//  5. Insert the immutable ballot record with receipt ID.
//  6. Commit the transaction.
//
// On serialization failure (PostgreSQL 40001), the entire operation is
// retried with exponential backoff up to maxSerializationRetries times.
func (r *VoteRepository) CastVoteAtomic(
	ctx context.Context,
	electionID string,
	voterTokenHash string,
	candidateID string,
) (*models.Ballot, error) {
	var ballot *models.Ballot
	var lastErr error

	for attempt := 0; attempt <= maxSerializationRetries; attempt++ {
		if attempt > 0 {
			// Exponential backoff with jitter to avoid thundering herd.
			backoff := time.Duration(1<<uint(attempt-1)) * time.Millisecond * 10
			jitter := time.Duration(rand.IntN(int(backoff / 2)))
			time.Sleep(backoff + jitter)
			log.Printf("[REPO] Retrying serializable transaction (attempt %d/%d)",
				attempt+1, maxSerializationRetries+1)
		}

		ballot, lastErr = r.executeCastVoteTx(ctx, electionID, voterTokenHash, candidateID)
		if lastErr == nil {
			return ballot, nil
		}

		// Check if the error is a serialization failure (40001).
		// If so, retry. Otherwise, return the error immediately.
		if !isSerializationError(lastErr) {
			return nil, lastErr
		}
	}

	return nil, fmt.Errorf("serializable transaction failed after %d retries: %w",
		maxSerializationRetries+1, lastErr)
}

// executeCastVoteTx runs the ballot-casting transaction once.
func (r *VoteRepository) executeCastVoteTx(
	ctx context.Context,
	electionID string,
	voterTokenHash string,
	candidateID string,
) (*models.Ballot, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{
		IsoLevel: pgx.Serializable,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to begin transaction: %w", err)
	}
	// Ensure rollback on any error path. Rollback after commit is a no-op.
	defer tx.Rollback(ctx)

	// Step 1: Verify the election is active.
	var electionStatus string
	err = tx.QueryRow(ctx,
		`SELECT status FROM elections WHERE id = $1`,
		electionID,
	).Scan(&electionStatus)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, models.ErrElectionNotFound
		}
		return nil, fmt.Errorf("failed to check election status: %w", err)
	}
	if electionStatus != "active" {
		return nil, models.ErrElectionClosed
	}

	// Step 2: Atomically flip voter state. This is the core double-vote prevention.
	// The WHERE has_voted = FALSE clause ensures that only the first concurrent
	// transaction to reach this row will succeed. Under SERIALIZABLE isolation,
	// any conflicting concurrent transaction will be aborted with error 40001.
	var voterID string
	err = tx.QueryRow(ctx,
		`UPDATE voters
		 SET has_voted = TRUE, voted_at = NOW()
		 WHERE voter_token_hash = $1 AND election_id = $2 AND has_voted = FALSE
		 RETURNING id`,
		voterTokenHash, electionID,
	).Scan(&voterID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			// Either the voter doesn't exist or has already voted.
			// Check which case it is for a more specific error.
			var exists bool
			checkErr := tx.QueryRow(ctx,
				`SELECT EXISTS(SELECT 1 FROM voters WHERE voter_token_hash = $1 AND election_id = $2)`,
				voterTokenHash, electionID,
			).Scan(&exists)
			if checkErr != nil {
				return nil, fmt.Errorf("failed to check voter existence: %w", checkErr)
			}
			if !exists {
				return nil, models.ErrInvalidVoter
			}
			return nil, models.ErrAlreadyVoted
		}
		return nil, fmt.Errorf("failed to update voter state: %w", err)
	}

	// Step 3: Atomically increment the candidate's vote count.
	var candidateExists bool
	err = tx.QueryRow(ctx,
		`UPDATE candidates
		 SET vote_count = vote_count + 1
		 WHERE id = $1 AND election_id = $2
		 RETURNING TRUE`,
		candidateID, electionID,
	).Scan(&candidateExists)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, models.ErrCandidateNotFound
		}
		return nil, fmt.Errorf("failed to increment vote count: %w", err)
	}

	// Step 4: Compute the SHA-256 ballot hash.
	// The hash incorporates all vote parameters plus a timestamp and nonce
	// to ensure uniqueness even for identical vote patterns.
	now := time.Now().UTC()
	nonce := uuid.New().String()
	receiptID := uuid.New().String()

	hashInput := fmt.Sprintf("%s|%s|%s|%s|%s",
		voterID, electionID, candidateID, now.Format(time.RFC3339Nano), nonce)
	hashBytes := sha256.Sum256([]byte(hashInput))
	ballotHash := hex.EncodeToString(hashBytes[:])

	// Step 5: Determine the leaf index (sequential per election).
	var leafIndex int
	err = tx.QueryRow(ctx,
		`SELECT COALESCE(MAX(leaf_index), -1) + 1 FROM ballots WHERE election_id = $1`,
		electionID,
	).Scan(&leafIndex)
	if err != nil {
		return nil, fmt.Errorf("failed to compute leaf index: %w", err)
	}

	// Step 6: Insert the immutable ballot record.
	ballot := &models.Ballot{
		ElectionID:  electionID,
		CandidateID: candidateID,
		VoterID:     voterID,
		ReceiptID:   receiptID,
		BallotHash:  ballotHash,
		LeafIndex:   leafIndex,
		CreatedAt:   now,
	}

	_, err = tx.Exec(ctx,
		`INSERT INTO ballots (election_id, candidate_id, voter_id, receipt_id, ballot_hash, leaf_index, created_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		ballot.ElectionID, ballot.CandidateID, ballot.VoterID,
		ballot.ReceiptID, ballot.BallotHash, ballot.LeafIndex, ballot.CreatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to insert ballot: %w", err)
	}

	// Step 7: Commit the SERIALIZABLE transaction.
	if commitErr := tx.Commit(ctx); commitErr != nil {
		return nil, fmt.Errorf("failed to commit transaction: %w", commitErr)
	}

	return ballot, nil
}

// isSerializationError checks if the error is a PostgreSQL serialization failure
// (SQLSTATE 40001), which occurs when concurrent SERIALIZABLE transactions
// conflict and one must be retried.
func isSerializationError(err error) bool {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code == "40001"
	}
	return false
}

// ============================================================================
// Election Queries
// ============================================================================

// GetElections returns all elections ordered by creation date descending.
func (r *VoteRepository) GetElections(ctx context.Context) ([]models.Election, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT id, title, description, status, created_at, updated_at
		 FROM elections ORDER BY created_at DESC`)
	if err != nil {
		return nil, fmt.Errorf("failed to query elections: %w", err)
	}
	defer rows.Close()

	var elections []models.Election
	for rows.Next() {
		var e models.Election
		if scanErr := rows.Scan(&e.ID, &e.Title, &e.Description, &e.Status, &e.CreatedAt, &e.UpdatedAt); scanErr != nil {
			return nil, fmt.Errorf("failed to scan election: %w", scanErr)
		}
		elections = append(elections, e)
	}

	if elections == nil {
		elections = []models.Election{}
	}

	return elections, rows.Err()
}

// GetElectionByID returns a single election by its UUID.
func (r *VoteRepository) GetElectionByID(ctx context.Context, id string) (*models.Election, error) {
	var e models.Election
	err := r.pool.QueryRow(ctx,
		`SELECT id, title, description, status, created_at, updated_at
		 FROM elections WHERE id = $1`, id,
	).Scan(&e.ID, &e.Title, &e.Description, &e.Status, &e.CreatedAt, &e.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, models.ErrElectionNotFound
		}
		return nil, fmt.Errorf("failed to query election: %w", err)
	}
	return &e, nil
}

// CreateElection inserts a new election with its candidates in a single transaction.
func (r *VoteRepository) CreateElection(
	ctx context.Context,
	title, description string,
	candidates []models.CandidateInput,
) (*models.Election, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer tx.Rollback(ctx)

	var election models.Election
	err = tx.QueryRow(ctx,
		`INSERT INTO elections (title, description)
		 VALUES ($1, $2)
		 RETURNING id, title, description, status, created_at, updated_at`,
		title, description,
	).Scan(&election.ID, &election.Title, &election.Description,
		&election.Status, &election.CreatedAt, &election.UpdatedAt)
	if err != nil {
		return nil, fmt.Errorf("failed to insert election: %w", err)
	}

	for _, c := range candidates {
		_, insertErr := tx.Exec(ctx,
			`INSERT INTO candidates (election_id, name, party, description)
			 VALUES ($1, $2, $3, $4)`,
			election.ID, c.Name, c.Party, c.Description,
		)
		if insertErr != nil {
			return nil, fmt.Errorf("failed to insert candidate %q: %w", c.Name, insertErr)
		}
	}

	if commitErr := tx.Commit(ctx); commitErr != nil {
		return nil, fmt.Errorf("failed to commit election creation: %w", commitErr)
	}

	return &election, nil
}

// ============================================================================
// Candidate Queries
// ============================================================================

// GetCandidates returns all candidates for a given election.
func (r *VoteRepository) GetCandidates(ctx context.Context, electionID string) ([]models.Candidate, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT id, election_id, name, party, description, vote_count, created_at
		 FROM candidates WHERE election_id = $1 ORDER BY name`,
		electionID,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to query candidates: %w", err)
	}
	defer rows.Close()

	var candidates []models.Candidate
	for rows.Next() {
		var c models.Candidate
		if scanErr := rows.Scan(&c.ID, &c.ElectionID, &c.Name, &c.Party,
			&c.Description, &c.VoteCount, &c.CreatedAt); scanErr != nil {
			return nil, fmt.Errorf("failed to scan candidate: %w", scanErr)
		}
		candidates = append(candidates, c)
	}

	if candidates == nil {
		candidates = []models.Candidate{}
	}

	return candidates, rows.Err()
}

// ============================================================================
// Voter Management
// ============================================================================

// RegisterVoter inserts a single voter token hash for an election.
func (r *VoteRepository) RegisterVoter(ctx context.Context, electionID, voterTokenHash string) error {
	_, err := r.pool.Exec(ctx,
		`INSERT INTO voters (voter_token_hash, election_id)
		 VALUES ($1, $2)
		 ON CONFLICT (voter_token_hash, election_id) DO NOTHING`,
		voterTokenHash, electionID,
	)
	if err != nil {
		return fmt.Errorf("failed to register voter: %w", err)
	}
	return nil
}

// ============================================================================
// Ballot Queries
// ============================================================================

// GetBallotByReceiptID returns a single ballot by its unique receipt ID.
func (r *VoteRepository) GetBallotByReceiptID(ctx context.Context, receiptID string) (*models.Ballot, error) {
	var b models.Ballot
	err := r.pool.QueryRow(ctx,
		`SELECT id, election_id, candidate_id, voter_id, receipt_id, ballot_hash,
		        leaf_index, merkle_root, created_at
		 FROM ballots WHERE receipt_id = $1`, receiptID,
	).Scan(&b.ID, &b.ElectionID, &b.CandidateID, &b.VoterID, &b.ReceiptID,
		&b.BallotHash, &b.LeafIndex, &b.MerkleRoot, &b.CreatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, models.ErrBallotNotFound
		}
		return nil, fmt.Errorf("failed to query ballot: %w", err)
	}
	return &b, nil
}

// GetAllBallotHashes returns all ballot hashes for an election, ordered by
// leaf index. These are used to reconstruct the Merkle tree for verification.
func (r *VoteRepository) GetAllBallotHashes(ctx context.Context, electionID string) ([]string, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT ballot_hash FROM ballots
		 WHERE election_id = $1 ORDER BY leaf_index ASC`,
		electionID,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to query ballot hashes: %w", err)
	}
	defer rows.Close()

	var hashes []string
	for rows.Next() {
		var h string
		if scanErr := rows.Scan(&h); scanErr != nil {
			return nil, fmt.Errorf("failed to scan ballot hash: %w", scanErr)
		}
		hashes = append(hashes, h)
	}

	if hashes == nil {
		hashes = []string{}
	}

	return hashes, rows.Err()
}

// GetTallyCounts returns the candidate tally for a specific election.
func (r *VoteRepository) GetTallyCounts(ctx context.Context, electionID string) ([]models.CandidateTally, int, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT id, name, party, vote_count
		 FROM candidates WHERE election_id = $1 ORDER BY vote_count DESC`,
		electionID,
	)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to query tally: %w", err)
	}
	defer rows.Close()

	var tallies []models.CandidateTally
	total := 0
	for rows.Next() {
		var t models.CandidateTally
		if scanErr := rows.Scan(&t.ID, &t.Name, &t.Party, &t.VoteCount); scanErr != nil {
			return nil, 0, fmt.Errorf("failed to scan tally: %w", scanErr)
		}
		total += t.VoteCount
		tallies = append(tallies, t)
	}

	if tallies == nil {
		tallies = []models.CandidateTally{}
	}

	return tallies, total, rows.Err()
}
