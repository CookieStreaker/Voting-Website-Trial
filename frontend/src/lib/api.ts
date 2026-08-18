/**
 * API client for the VoteNet 2026 backend.
 * All functions are typed and handle error responses consistently.
 */

const API_BASE = "/api/v1";

/** Generic typed fetch wrapper with error handling. */
async function apiFetch<T>(
  path: string,
  options?: RequestInit
): Promise<T> {
  const url = `${API_BASE}${path}`;
  const res = await fetch(url, {
    headers: { "Content-Type": "application/json", ...options?.headers },
    ...options,
  });

  if (!res.ok) {
    const error = await res.json().catch(() => ({
      message: res.statusText,
      code: res.status,
    }));
    throw new ApiError(error.message || res.statusText, res.status);
  }

  return res.json();
}

/** Custom error class for API errors with HTTP status code. */
export class ApiError extends Error {
  status: number;
  constructor(message: string, status: number) {
    super(message);
    this.name = "ApiError";
    this.status = status;
  }
}

// ============================================================================
// Types
// ============================================================================

export interface Election {
  id: string;
  title: string;
  description: string;
  status: string;
  created_at: string;
  updated_at: string;
}

export interface Candidate {
  id: string;
  election_id: string;
  name: string;
  party: string;
  description: string;
  vote_count: number;
  created_at: string;
}

export interface CastVoteResponse {
  receipt_id: string;
  ballot_hash: string;
  merkle_root: string;
  leaf_index: number;
  cast_at: string;
}

export interface TallyUpdate {
  election_id: string;
  candidates: CandidateTally[];
  total_votes: number;
  timestamp: string;
}

export interface CandidateTally {
  id: string;
  name: string;
  party: string;
  vote_count: number;
}

export interface MerkleProofResponse {
  receipt_id: string;
  ballot_hash: string;
  leaf_index: number;
  merkle_root: string;
  siblings: string[];
  directions: number[];
  verified: boolean;
}

export interface RegisterVotersResponse {
  election_id: string;
  voter_tokens: string[];
  count: number;
}

// ============================================================================
// API Functions
// ============================================================================

/** Fetch all elections. */
export function getElections(): Promise<Election[]> {
  return apiFetch<Election[]>("/elections");
}

/** Fetch a single election by ID. */
export function getElection(id: string): Promise<Election> {
  return apiFetch<Election>(`/elections/${id}`);
}

/** Create a new election with candidates. */
export function createElection(data: {
  title: string;
  description: string;
  candidates: { name: string; party: string; description: string }[];
}): Promise<Election> {
  return apiFetch<Election>("/elections", {
    method: "POST",
    body: JSON.stringify(data),
  });
}

/** Register voter tokens for an election. */
export function registerVoters(
  electionId: string,
  count: number
): Promise<RegisterVotersResponse> {
  return apiFetch<RegisterVotersResponse>(
    `/elections/${electionId}/register-voters`,
    {
      method: "POST",
      body: JSON.stringify({ count }),
    }
  );
}

/** Fetch candidates for an election. */
export function getCandidates(electionId: string): Promise<Candidate[]> {
  return apiFetch<Candidate[]>(`/elections/${electionId}/candidates`);
}

/** Cast a vote. */
export function castVote(data: {
  election_id: string;
  voter_token: string;
  candidate_id: string;
}): Promise<CastVoteResponse> {
  return apiFetch<CastVoteResponse>("/votes/cast", {
    method: "POST",
    body: JSON.stringify(data),
  });
}

/** Verify a ballot's Merkle inclusion proof. */
export function verifyBallot(receiptId: string): Promise<MerkleProofResponse> {
  return apiFetch<MerkleProofResponse>(`/votes/verify/${receiptId}`);
}

/** Fetch the current tally for an election. */
export function getTally(electionId: string): Promise<TallyUpdate> {
  return apiFetch<TallyUpdate>(`/votes/tally/${electionId}`);
}
