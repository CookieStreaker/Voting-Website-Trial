-- 001_init.sql
-- Voting Platform Schema — Designed for SERIALIZABLE isolation level.
-- All tables use UUID primary keys for distributed-safe ID generation.
-- The voters table uses a unique constraint on (voter_token_hash, election_id)
-- combined with an atomic UPDATE ... WHERE has_voted = FALSE pattern to prevent
-- double-voting at the database level regardless of application concurrency.

-- Enable UUID generation support.
CREATE EXTENSION IF NOT EXISTS "pgcrypto";

-- ============================================================================
-- Elections: Top-level entity representing a single voting event.
-- ============================================================================
CREATE TABLE IF NOT EXISTS elections (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    title         TEXT NOT NULL,
    description   TEXT NOT NULL DEFAULT '',
    status        TEXT NOT NULL DEFAULT 'active'
                  CHECK (status IN ('active', 'closed')),
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Index for listing active elections efficiently.
CREATE INDEX IF NOT EXISTS idx_elections_status ON elections(status);

-- ============================================================================
-- Candidates: Contestants within an election.
-- vote_count is atomically incremented inside the SERIALIZABLE transaction.
-- ============================================================================
CREATE TABLE IF NOT EXISTS candidates (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    election_id   UUID NOT NULL REFERENCES elections(id) ON DELETE CASCADE,
    name          TEXT NOT NULL,
    party         TEXT NOT NULL DEFAULT '',
    description   TEXT NOT NULL DEFAULT '',
    vote_count    INTEGER NOT NULL DEFAULT 0
                  CHECK (vote_count >= 0),
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Index for fetching candidates by election.
CREATE INDEX IF NOT EXISTS idx_candidates_election ON candidates(election_id);

-- ============================================================================
-- Voters: Registered voter tokens per election.
-- The UNIQUE constraint on (voter_token_hash, election_id) ensures each token
-- can only be used once per election. The has_voted flag is flipped atomically
-- inside a SERIALIZABLE transaction to prevent double-voting.
-- ============================================================================
CREATE TABLE IF NOT EXISTS voters (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    voter_token_hash  TEXT NOT NULL,
    election_id       UUID NOT NULL REFERENCES elections(id) ON DELETE CASCADE,
    has_voted         BOOLEAN NOT NULL DEFAULT FALSE,
    voted_at          TIMESTAMPTZ,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(voter_token_hash, election_id)
);

-- Index for the atomic vote-casting UPDATE query performance.
CREATE INDEX IF NOT EXISTS idx_voters_token_election ON voters(voter_token_hash, election_id)
    WHERE has_voted = FALSE;

-- ============================================================================
-- Ballots: Immutable cryptographic audit trail of every cast vote.
-- Each ballot contains a SHA-256 hash computed from vote parameters and a
-- unique receipt_id that voters can use to verify their ballot inclusion
-- in the Merkle tree.
-- ============================================================================
CREATE TABLE IF NOT EXISTS ballots (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    election_id   UUID NOT NULL REFERENCES elections(id) ON DELETE CASCADE,
    candidate_id  UUID NOT NULL REFERENCES candidates(id) ON DELETE CASCADE,
    voter_id      UUID NOT NULL REFERENCES voters(id) ON DELETE CASCADE,
    receipt_id    TEXT UNIQUE NOT NULL,
    ballot_hash   TEXT NOT NULL,
    leaf_index    INTEGER NOT NULL,
    merkle_root   TEXT NOT NULL DEFAULT '',
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Index for receipt-based lookups (verification endpoint).
CREATE INDEX IF NOT EXISTS idx_ballots_receipt ON ballots(receipt_id);

-- Index for fetching all ballot hashes per election (Merkle tree construction).
CREATE INDEX IF NOT EXISTS idx_ballots_election_leaf ON ballots(election_id, leaf_index);

-- ============================================================================
-- Seed data: Default election with candidates for immediate testing.
-- ============================================================================
INSERT INTO elections (id, title, description, status)
VALUES (
    'a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a11',
    'Election 2026 — National Leadership',
    'VoteNet 2026 national leadership election. Cast your ballot for the candidate who will shape our future.',
    'active'
) ON CONFLICT (id) DO NOTHING;

INSERT INTO candidates (id, election_id, name, party, description) VALUES
(
    'b1eebc99-9c0b-4ef8-bb6d-6bb9bd380a22',
    'a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a11',
    'Marcus Sterling',
    'Unity Party',
    'Focusing on renewable energy and urban technology infrastructure.'
),
(
    'c2eebc99-9c0b-4ef8-bb6d-6bb9bd380a33',
    'a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a11',
    'Elena Rodriguez',
    'Reform Alliance',
    'Prioritizing education reform and social equity programs.'
)
ON CONFLICT (id) DO NOTHING;
