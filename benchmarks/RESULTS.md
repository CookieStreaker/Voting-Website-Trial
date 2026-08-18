# VoteNet 2026 — Benchmark Results

> **Generated:** Pending — run `make benchmark` to populate.
> **Environment:** Docker Compose (PostgreSQL 16, Redis 7, Go Backend)
> **Test:** k6 stress test — 100 VUs, 10,000 iterations

## Configuration

| Parameter | Value |
|---|---|
| Virtual Users (VUs) | 100 |
| Total Iterations | 10,000 |
| Valid Voters | 8,000 |
| Double-Vote Attempts | 2,000 |
| Isolation Level | `SERIALIZABLE` |

## Results

| Metric | Value | Target | Status |
|---|---|---|---|
| Ballots Cast | — | 8,000 | ⏳ Pending |
| Double-Votes Blocked | — | 2,000 | ⏳ Pending |
| Server 5xx Errors | — | 0 | ⏳ Pending |
| p95 Latency | — | <10ms | ⏳ Pending |
| p99 Latency | — | — | ⏳ Pending |
| Avg Latency | — | — | ⏳ Pending |

> Run `make benchmark` to execute the k6 stress test and populate these results.
