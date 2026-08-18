# VoteNet 2026 — Secure Distributed Voting Platform

A cryptographically auditable, high-performance distributed voting engine built with **Go 1.24+**, **Next.js 15**, **PostgreSQL 16** (SERIALIZABLE isolation), **Redis 7** Pub/Sub, and **SHA-256 Merkle Tree** verification.

## Architecture

```
┌─────────────────────┐     ┌─────────────────────┐
│   Next.js Frontend  │────▶│    Go HTTP Server    │
│     :3000           │     │      :8080           │
│  - Voting Terminal  │     │  - REST API          │
│  - Admin Dashboard  │◀───│  - SSE Streaming     │
│  - Audit Inspector  │SSE │  - Merkle Engine     │
└─────────────────────┘     └──────┬──────┬────────┘
                                   │      │
                           ┌───────▼──┐ ┌─▼────────┐
                           │PostgreSQL│ │  Redis 7  │
                           │   16     │ │  Pub/Sub  │
                           │SERIALIZ. │ │   :6379   │
                           │  :5432   │ └───────────┘
                           └──────────┘
```

## Features

- **Zero-Trust Double-Vote Prevention** — PostgreSQL SERIALIZABLE transactions with atomic `UPDATE ... WHERE has_voted = FALSE RETURNING id` pattern
- **SHA-256 Merkle Tree** — Full in-memory implementation with proof generation and stateless verification
- **Real-Time Streaming** — Redis Pub/Sub → SSE hub → live dashboard updates
- **Cryptographic Receipts** — Every vote produces a SHA-256 hash, receipt ID, and Merkle leaf index
- **100 VU Stress Tested** — k6 benchmark suite validates ACID integrity under concurrent load

## Quick Start

### Prerequisites

- Docker & Docker Compose
- (Optional) Go 1.24+ for local development
- (Optional) Node.js 20+ for frontend development
- (Optional) k6 for benchmarking

### Start Everything

```bash
# Start all 4 services (PostgreSQL, Redis, Backend, Frontend)
make dev

# Or without Make:
docker compose up --build
```

- **Frontend:** http://localhost:3000
- **Backend API:** http://localhost:8080
- **Health Check:** http://localhost:8080/health

### Seed Test Data

The database is automatically seeded with a default election and two candidates on startup. To register voter tokens:

```bash
# Register 100 voter tokens (returns plain-text tokens)
make seed

# Or manually:
curl -X POST http://localhost:8080/api/v1/elections/a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a11/register-voters \
  -H "Content-Type: application/json" \
  -d '{"count": 100}'
```

## API Reference

| Method | Endpoint | Description |
|--------|----------|-------------|
| `GET` | `/health` | Service health check |
| `GET` | `/api/v1/elections` | List all elections |
| `GET` | `/api/v1/elections/{id}` | Get election details |
| `POST` | `/api/v1/elections` | Create new election |
| `POST` | `/api/v1/elections/{id}/register-voters` | Register voter tokens |
| `GET` | `/api/v1/elections/{id}/candidates` | List candidates |
| `POST` | `/api/v1/votes/cast` | Cast a ballot |
| `GET` | `/api/v1/votes/verify/{receipt_id}` | Verify Merkle proof |
| `GET` | `/api/v1/votes/tally/{election_id}` | Get current tally |
| `GET` | `/api/v1/stream/tally/{election_id}` | SSE tally stream |

### Cast Vote Request

```json
POST /api/v1/votes/cast
{
  "election_id": "a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a11",
  "voter_token": "your-unique-voter-token",
  "candidate_id": "b1eebc99-9c0b-4ef8-bb6d-6bb9bd380a22"
}
```

### Cast Vote Response (201)

```json
{
  "receipt_id": "3fa85f64-5717-4562-b3fc-2c963f66afa6",
  "ballot_hash": "a1b2c3d4e5f6...64-char-hex-sha256...",
  "merkle_root": "",
  "leaf_index": 42,
  "cast_at": "2026-08-18T12:00:00Z"
}
```

### Double Vote Response (409)

```json
{
  "error": "Conflict",
  "code": 409,
  "message": "you have already voted in this election"
}
```

## Security Model

1. **Voter Token Hashing** — Plain-text tokens are SHA-256 hashed on the server before database lookup. The database never stores plain-text tokens.

2. **SERIALIZABLE Isolation** — All vote-casting operations run inside PostgreSQL SERIALIZABLE transactions, preventing phantom reads and write skew anomalies.

3. **Serialization Retry** — On PostgreSQL error code 40001 (serialization failure), transactions are retried up to 3 times with exponential backoff + jitter.

4. **Merkle Tree Verification** — Any voter can independently verify their ballot's inclusion in the election's Merkle tree using only their receipt ID.

## Development

```bash
# Run Go tests (includes Merkle tree unit tests)
make test

# Run k6 stress test
make benchmark

# View logs
make logs

# Clean up
make clean
```

## Project Structure

```
voting-platform/
├── backend/                  # Go 1.24+ HTTP server
│   ├── cmd/server/main.go    # Entry point
│   └── internal/
│       ├── config/           # Environment configuration
│       ├── database/         # pgxpool + migrations
│       ├── merkle/           # SHA-256 Merkle tree engine
│       ├── models/           # Domain entities + errors
│       ├── repository/       # SERIALIZABLE data access
│       ├── service/          # Business logic
│       └── transport/http/   # Handlers, router, SSE, middleware
├── frontend/                 # Next.js 15 + Tailwind CSS
│   └── src/
│       ├── app/              # Pages (/, /admin, /verify)
│       ├── components/       # React components
│       ├── hooks/            # useSSE custom hook
│       └── lib/              # API client
├── benchmarks/               # k6 stress test suite
├── docker-compose.yml        # Full stack orchestration
├── Makefile                  # Build & run commands
└── README.md                 # This file
```

## License

MIT
