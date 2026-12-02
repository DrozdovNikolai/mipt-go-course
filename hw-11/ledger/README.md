# Ledger: Homework 11

Ledger exposes a service interface and a factory. The existing entities and
validation moved to `internal/domain`; SQL moved to `internal/repository/pg`;
validation and budget checks are called from `internal/service`.

`ledger.New(ctx)` returns `(Service, closeFn, error)`. It creates PostgreSQL and
Redis connections, builds the repositories, and injects them into the service.
The service uses only domain interfaces. The factory passes the caller's context
to PostgreSQL's startup ping and returns a function that closes both connections.
There is no package-level database or Redis client.

Public aliases in `main.go` allow Gateway to keep using `ledger.Transaction`,
`ledger.Budget`, and `ledger.Service` without accessing internal packages.
See the [API examples](../README.md#check-the-api).

## Database and startup

Apply Goose migrations to PostgreSQL before starting Gateway. The
[Compose instructions](../README.md#run) include the database URL for the host.
To roll back the latest migration, use the same Goose command with `down`
instead of `up`.

The tables use the columns and constraints from the assignment. The additional
`budgets.period` column preserves the monthly/yearly budget behavior from homework 06.

Gateway initializes Ledger inside its own process. See the [environment
settings](../README.md#configuration) and the [separate Ledger image
build](../README.md#build-the-images-and-run-gateway-directly).

The separate DB settings use `sslmode=disable`. Connection setup calls
`sql.Open("pgx", dsn)` and `PingContext(ctx)`, then uses a pool of 10 open and 5 idle
connections. Redis implements the domain report-cache interface with the same key,
JSON encoding, and TTL as homework 07. Both connections are logged.

## Storage and reports

The service validates budgets and transactions. `AddTransaction` asks its budget
repository for the category limit and its transaction repository for the sum,
then rejects an exceeded budget or asks the repository to insert the expense.
A category without a budget has no limit. Repositories keep the original UPSERT,
list ordering, generated IDs, and monthly/yearly filtering.
A single Ledger service coordinates writes per category. Its category lock covers
the budget check and insert for single and bulk requests, as well as budget
updates. Other categories proceed independently. This lock is local to the
process. See the [bulk import example](../README.md#check-the-api).

`GetReportSummary(ctx, from, to)` returns the same map of category totals. The
service asks the report-cache interface first. On a miss, it asks the transaction
repository for distinct categories and sums each category concurrently with the request context.
The service waits for the workers before merging their results and caching the report. The
Redis implementation uses `report:summary:<from>:<to>` and a 30-second TTL. Cache hits and misses are logged. An existing cached report may
show the previous values until its TTL expires.

Call the report twice through Gateway:

```sh
curl 'http://localhost:8080/api/reports/summary?from=2026-11-01&to=2026-11-30'
curl 'http://localhost:8080/api/reports/summary?from=2026-11-01&to=2026-11-30'
```

The terminal shows `Report cache miss`, then `Report cache hit`.
See [test instructions](../README.md#tests) for the original validation and storage scenarios.
