# Homework 09: Concurrent expense reports

Gateway and Ledger run in one Go process. The handler passes the request context
through the homework 08 service and repository interfaces to PostgreSQL and Redis.

## Expense summary

Both dates in `GET /api/reports/summary?from=YYYY-MM-DD&to=YYYY-MM-DD` are
required and inclusive. The response contains one total per category with expenses
in that interval. An interval with no expenses returns `{}`. A missing or invalid date or a
start date after the end date returns HTTP 400 with a JSON error.

```sh
curl -i 'http://localhost:8080/api/reports/summary?from=2026-11-01&to=2026-11-30'
```

Example response with food and travel expenses:

```json
{"food":1234.56,"travel":789}
```

On a Redis cache miss Ledger selects the distinct categories in the interval.
Each goroutine queries one category and writes its result to its own slice element.
After `WaitGroup.Wait()`, the service builds the map and caches it for 30 seconds.
A ticker logs progress every 400 ms during the calculation. The service stops
the heartbeat and waits for it to exit before returning.

## Request timeouts

Every API request has a **2s** deadline by default. Set `REQUEST_TIMEOUT` to a
positive Go duration (for example `50ms`) before starting Gateway to override it.
If the deadline expires or the request context is canceled, the response is
**504 Gateway Timeout** with `{"error":"request timed out or canceled"}`.
A client that has already disconnected cannot receive the response.

To reproduce a timeout even with a small dataset, use the test database from
[Tests](#tests). Point Gateway's `DATABASE_URL` at that database and use
`REDIS_DB=1`. Start Gateway with `$env:REQUEST_TIMEOUT = "50ms"` in PowerShell.
In another terminal, open an interactive database session:

```sh
docker compose exec postgres psql -U postgres -d cashapp_test
```

Run `BEGIN;` and `LOCK TABLE expenses IN ACCESS EXCLUSIVE MODE;` in that
session and leave it open. Request a date range that is not in the 30-second
cache. PostgreSQL will wait on the lock and the request deadline will cancel
the query. Look for HTTP 504 and `Report canceled; heartbeat stopped` in the
Gateway log. A 50 ms deadline expires before the first tick. Use `900ms` to see
the progress messages too. Release the lock with `ROLLBACK;`, then repeat the
request to see HTTP 200. Remove the override with
`Remove-Item Env:REQUEST_TIMEOUT` and restart Gateway for the default.

## Run

Requires Go 1.27 or later and Docker with Compose. From `hw-09`, in PowerShell:

```powershell
docker compose up -d --wait
go install github.com/pressly/goose/v3/cmd/goose@v3.29.0
$env:Path += ";$(go env GOPATH)\bin"

$env:DATABASE_URL = "postgres://postgres:postgres@127.0.0.1:15432/cashapp?sslmode=disable"
$env:REDIS_ADDR = "127.0.0.1:16379"
$env:REDIS_DB = "0"
$env:REDIS_PASSWORD = ""

goose -dir ./ledger/migrations postgres "$env:DATABASE_URL" up
cd gateway
go run .
```

Compose creates the `cashapp` database with `postgres` / `postgres` credentials.
Its local ports are 15432 for PostgreSQL and 16379 for Redis to avoid conflicts
with existing services. The application reads environment variables from the
terminal; `.env.example` is a reference, not an automatically loaded Go config.

Gateway still listens on `:8080` and runs in one process with Ledger. Compose
intentionally reuses the `mipt-go-hw07` project and its existing volume: the homework uses the same tables. Both connections are
logged, and a connection failure stops startup.

To roll back the latest migration, run from `hw-09`:

```powershell
goose -dir ./ledger/migrations postgres "$env:DATABASE_URL" down
```

Each SQL file contains Goose `Up` and `Down` sections. One rollback drops
`expenses`; the next drops `budgets`. Apply `up` before running the application.
In Bash, use `export NAME=value` for the variables and `"$DATABASE_URL"` in Goose commands.

See [Ledger configuration](ledger/README.md) and the
[Gateway cURL examples](gateway/README.md). Create a budget and an expense, restart
Gateway with the same database settings, then repeat the GET requests: their
values and IDs remain in PostgreSQL. The Docker volume also survives container restarts.

## Tests

Run the validation, HTTP, startup and report cancellation tests:

```sh
cd ledger
go test ./...
cd ../gateway
go test ./...
```

The service cancellation test waits for two category queries to start, cancels the context,
and checks that both workers have finished when the report returns. Use
`go test -race ./...` in each module to run with the Go race detector.

Validation tests live in the domain package. Gateway HTTP tests receive a small
stub implementing `Service`, so they check DTOs and error mapping without knowing
about SQL. The actual budget rule and PostgreSQL writes are checked through the
real factory by Ledger's integration tests.

For those tests, use the existing `cashapp_test` database from homework 07. If it
does not exist, create it once from `hw-09`:

```sh
docker compose exec postgres createdb -U postgres cashapp_test
```

Apply the migrations and run Ledger integration tests, from `hw-09` in
PowerShell:

```powershell
$env:TEST_DATABASE_URL = "postgres://postgres:postgres@127.0.0.1:15432/cashapp_test?sslmode=disable"
goose -dir ./ledger/migrations postgres "$env:TEST_DATABASE_URL" up
$env:REDIS_ADDR = "127.0.0.1:16379"
$env:REDIS_DB = "1"
cd ledger
go test -tags=integration ./...
```

Each scenario clears the tables in this dedicated test database; its name must
end in `_test`. The factory itself never clears tables or applies migrations.
Use the [cURL walkthrough](gateway/README.md#check-the-api) for the full HTTP chain.
