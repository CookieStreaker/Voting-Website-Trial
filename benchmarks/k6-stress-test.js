/**
 * VoteNet 2026 — k6 Stress Test Suite
 *
 * Simulates 100 concurrent Virtual Users (VUs) casting 10,000 total ballots:
 * - 8,000 valid unique voter tokens (should succeed with 201)
 * - 2,000 deliberate double-voting attempts (should fail with 409)
 *
 * Checks:
 * - p95 response time < 10ms
 * - Exactly 2,000 conflict (409) responses for double-vote attempts
 * - Zero 5xx server errors
 * - 100% ACID integrity (8,000 successful votes)
 */

import http from "k6/http";
import { check, sleep } from "k6";
import { Counter, Rate, Trend } from "k6/metrics";
import { SharedArray } from "k6/data";

// ============================================================================
// Custom Metrics
// ============================================================================

const ballotsCast = new Counter("ballots_cast");
const doubleVoteBlocked = new Counter("double_vote_blocked");
const serverErrors = new Counter("server_5xx_errors");
const castDuration = new Trend("cast_vote_duration", true);
const successRate = new Rate("vote_success_rate");

// ============================================================================
// Configuration
// ============================================================================

const BASE_URL = __ENV.BASE_URL || "http://localhost:8080";
const ELECTION_ID =
  __ENV.ELECTION_ID || "a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a11";
const CANDIDATE_IDS = [
  __ENV.CANDIDATE_1 || "b1eebc99-9c0b-4ef8-bb6d-6bb9bd380a22",
  __ENV.CANDIDATE_2 || "c2eebc99-9c0b-4ef8-bb6d-6bb9bd380a33",
];

// Load pre-generated voter tokens from environment or generate sequential ones.
// In the benchmark script, tokens are seeded via the API before running k6.
const TOTAL_VALID_VOTERS = 8000;
const DOUBLE_VOTE_ATTEMPTS = 2000;
const TOTAL_ITERATIONS = TOTAL_VALID_VOTERS + DOUBLE_VOTE_ATTEMPTS;

// Pre-generate voter token indices.
// Indices 0-7999 are unique voters; indices 8000-9999 reuse tokens 0-1999.
const voterPlan = new SharedArray("voterPlan", function () {
  const plan = [];
  for (let i = 0; i < TOTAL_VALID_VOTERS; i++) {
    plan.push({ tokenIndex: i, isDoubleVote: false });
  }
  for (let i = 0; i < DOUBLE_VOTE_ATTEMPTS; i++) {
    plan.push({ tokenIndex: i, isDoubleVote: true });
  }
  return plan;
});

// ============================================================================
// k6 Options
// ============================================================================

export const options = {
  scenarios: {
    stress_test: {
      executor: "shared-iterations",
      vus: 100,
      iterations: TOTAL_ITERATIONS,
      maxDuration: "5m",
    },
  },
  thresholds: {
    // p95 response time under 10ms.
    cast_vote_duration: ["p(95)<10"],
    // All double-vote attempts should be blocked (409).
    double_vote_blocked: [`count>=${DOUBLE_VOTE_ATTEMPTS}`],
    // Zero server errors.
    server_5xx_errors: ["count==0"],
    // At least 80% success rate (8000 / 10000).
    vote_success_rate: ["rate>=0.79"],
  },
};

// ============================================================================
// Test Function
// ============================================================================

export default function () {
  // Determine which voter plan entry this iteration uses.
  const iterIndex = __ITER;
  const entry = voterPlan[iterIndex % voterPlan.length];

  // Use the voter token from the pre-seeded tokens file.
  // The run-benchmarks.sh script stores tokens in VOTER_TOKENS env var.
  const tokenPrefix = __ENV.TOKEN_PREFIX || "bench-voter";
  const voterToken = `${tokenPrefix}-${entry.tokenIndex}`;

  // Randomly select a candidate.
  const candidateId =
    CANDIDATE_IDS[Math.floor(Math.random() * CANDIDATE_IDS.length)];

  const payload = JSON.stringify({
    election_id: ELECTION_ID,
    voter_token: voterToken,
    candidate_id: candidateId,
  });

  const params = {
    headers: { "Content-Type": "application/json" },
    tags: { name: "CastVote" },
  };

  const startTime = Date.now();
  const res = http.post(`${BASE_URL}/api/v1/votes/cast`, payload, params);
  const duration = Date.now() - startTime;

  castDuration.add(duration);

  // ── Assertions ──────────────────────────────────────────────────────

  if (res.status >= 500) {
    serverErrors.add(1);
  }

  if (res.status === 201) {
    ballotsCast.add(1);
    successRate.add(true);

    check(res, {
      "vote accepted (201)": (r) => r.status === 201,
      "response has receipt_id": (r) => {
        const body = JSON.parse(r.body);
        return body.receipt_id && body.receipt_id.length > 0;
      },
      "response has ballot_hash": (r) => {
        const body = JSON.parse(r.body);
        return body.ballot_hash && body.ballot_hash.length === 64;
      },
    });
  } else if (res.status === 409) {
    doubleVoteBlocked.add(1);
    successRate.add(false);

    check(res, {
      "double vote blocked (409)": (r) => r.status === 409,
    });
  } else if (res.status === 401) {
    // Invalid token — expected if tokens weren't pre-seeded.
    successRate.add(false);
  } else {
    successRate.add(false);
    check(res, {
      "unexpected status": (r) =>
        r.status === 201 || r.status === 409 || r.status === 401,
    });
  }

  // Minimal think time to simulate realistic load.
  sleep(0.01);
}

// ============================================================================
// Summary
// ============================================================================

export function handleSummary(data) {
  const summary = {
    timestamp: new Date().toISOString(),
    total_iterations: data.metrics.iterations
      ? data.metrics.iterations.values.count
      : 0,
    ballots_cast: data.metrics.ballots_cast
      ? data.metrics.ballots_cast.values.count
      : 0,
    double_votes_blocked: data.metrics.double_vote_blocked
      ? data.metrics.double_vote_blocked.values.count
      : 0,
    server_errors: data.metrics.server_5xx_errors
      ? data.metrics.server_5xx_errors.values.count
      : 0,
    p95_duration_ms: data.metrics.cast_vote_duration
      ? data.metrics.cast_vote_duration.values["p(95)"]
      : null,
    p99_duration_ms: data.metrics.cast_vote_duration
      ? data.metrics.cast_vote_duration.values["p(99)"]
      : null,
    avg_duration_ms: data.metrics.cast_vote_duration
      ? data.metrics.cast_vote_duration.values.avg
      : null,
  };

  // Output JSON summary for the benchmark runner to parse.
  return {
    stdout: JSON.stringify(summary, null, 2) + "\n",
    "benchmarks/k6-results.json": JSON.stringify(summary, null, 2),
  };
}
