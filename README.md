# Transaction engine

A Go backend that moves money between accounts: credits, debits and transfers over a REST API,
on PostgreSQL. I built it during my Insider internship in the summer of 2025 and came back in
December 2026 to fix how it handled money.

## The part that matters: posting a transaction

The first version read a balance, changed it in Go and wrote it back. Under load that loses money.
Measured on that code, with 200 requests at once:

| | Expected | First version | Now |
|---|--:|--:|--:|
| 200 credits of 1.00 to an account holding 1.00 | 201.00 | 3.00 | 201.00 |
| Debits of 100.00 that succeed on a balance of 100.00 | 1 | 102 | 1 |

What changed, in [`ledger_postgres.go`](internal/repository/ledger_postgres.go):

- **One database transaction** covers both balances and the transaction record. All of it happens
  or none of it does.
- **Rows are locked before they are read** (`SELECT ... FOR UPDATE`), so two requests cannot act on
  the same old balance.
- **Locks are taken in user ID order**, so A→B and B→A at the same moment cannot deadlock.
- **Amounts are integers** in minor units ([`money.go`](internal/domain/money.go)), never floats.
  `0.305` is refused, not rounded.

The [tests](internal/repository/ledger_postgres_test.go) run hundreds of concurrent posts against a
real PostgreSQL and check that every balance equals the sum of its recorded transactions.

## What else is in it

- JWT authentication, with admin and user roles and a Redis denylist for logged-out tokens
- A worker pool: 5 workers on a queue of 100, for single tasks and batches
- Balance now, per day, and at any point in time, computed from the transaction history
- Per-user limits: per transaction, daily total, count in a window, minimum interval
- Redis response cache, Prometheus metrics, Grafana dashboards and Jaeger traces

## Run it

```bash
docker compose up -d --build
```

| | |
|---|---|
| API | http://localhost:8080/api/v1 |
| Grafana | http://localhost:3000 (admin / admin) |
| Prometheus | http://localhost:9090 |
| Jaeger | http://localhost:16686 |

The schema is created the first time the database starts. The credentials and JWT secret in
`docker-compose.yml` are for local use only.

The app reads `PORT`, `DB_URL`, `JWT_SECRET`, `REDIS_URL` and `JAEGER_URL`.

## Test it

The tests need a PostgreSQL with the schema in `migrations/`. With the compose database running:

```bash
go test -race ./...
```

## Known gaps

- Creating a scheduled transaction fails validation, so scheduling does not work yet.
- The worker and scheduling endpoints check that you are logged in, not whose account you name.
- The queue lives in memory: tasks still waiting when the process stops are lost.
- A transfer counts towards the sender's limits even if it then fails.
- The cache hit ratio metric is a fixed placeholder, not a measurement.

## Layout

```
cmd/backend            entry point and wiring
internal/domain        types and interfaces
internal/service       business rules
internal/repository    PostgreSQL
internal/handler       HTTP handlers
internal/middleware    auth, cache, metrics, tracing
internal/worker        worker pool and batches
migrations             schema
```
