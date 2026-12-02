# Homework 12: Gateway and Ledger over gRPC

Gateway accepts HTTP and calls Ledger using the generated gRPC client. Ledger
owns the PostgreSQL and Redis connections and calls the homework 11 service.
One bulk request makes one RPC, so validation, budget checks and the worker
pool all run in Ledger. Run the commands below **from the repository root**.

## Start and stop

Install Docker with Compose and GNU Make. Copy the example once and edit the
ports and credentials for your machine.

```sh
cp .env.example .env
make migrate-up
make compose-up
docker compose ps -a
curl http://localhost:8080/ping
curl http://localhost:8080/ready
curl http://localhost:8080/api/transactions
```

`make migrate-up` starts PostgreSQL, waits for its health check and runs Goose
inside the Compose network using `DATABASE_URL`. On a fresh checkout,
`make compose-up` also handles migrations on its own. Ledger starts after
Goose exits successfully and Redis is healthy. Gateway connects to
`LEDGER_ADDR` and Compose waits for its HTTP readiness check. The migration
container showing `Exited (0)` means it finished.

`make logs` follows Gateway, Ledger and PostgreSQL. `make compose-down` removes
the containers and keeps the database volume. `make migrate-down` rolls back
one migration (the latest one drops the expenses table).

## HTTP checks

The commands use Bash and the default HTTP port. On a fresh database they save
two expenses totalling 35. The keys, empty lists and date format match homework 11.

```sh
api=http://localhost:8080/api
curl -i "$api/budgets" -H 'Content-Type: application/json' \
  -d '{"Category":"food","Limit":100}'
curl -i "$api/budgets"

curl -i "$api/transactions" -H 'Content-Type: application/json' \
  -d '{"Category":"food","Amount":25,"Date":"2026-12-03"}'
curl -i "$api/transactions"

curl -i "$api/transactions/bulk?workers=2" -H 'Content-Type: application/json' \
  -d '[{"Category":"food","Amount":10,"Date":"2026-12-03"},{"Category":"food","Amount":0,"Date":"2026-12-03"}]'
curl -i "$api/reports/summary?from=2026-12-03&to=2026-12-03"
```

The two single POSTs return 201. Bulk returns 200 with one accepted item and
one rejected item at index 1. The report returns `{"food":35}`; Redis caches it
for 30 seconds. Gateway passes the HTTP request context (including its deadline)
to every business RPC.

| Ledger gRPC status | HTTP result |
| --- | --- |
| `InvalidArgument` | 400, invalid fields or report dates |
| `FailedPrecondition` / `Aborted` | 409, budget exceeded |
| `DeadlineExceeded` / `Canceled` | 504, request timed out or canceled |
| Other failures, including `Internal` and `Unavailable` | 500, internal Ledger error |

`GET /ping` checks the HTTP process. `GET /ready` calls Ledger's standard gRPC
health check, which pings PostgreSQL and Redis. A ready stack returns
`{"status":"ready"}`. When Ledger is unreachable or a dependency is down, the
probe returns 503. SIGINT and SIGTERM drain in-flight HTTP requests and RPCs for up to
`SHUTDOWN_TIMEOUT` before forcing shutdown and releasing the connections.

## Configuration

Compose reads the root `.env`; exported shell variables override its values.

| Variable | Compose default / purpose |
| --- | --- |
| `HTTP_PORT` | `8080`, Gateway listener and published port |
| `LEDGER_ADDR` | `ledger:50051` in Compose. Gateway's standalone default is `localhost:50051` |
| `GRPC_PORT` | `50051`, Ledger listener, published on loopback. Update `LEDGER_ADDR` when changing this |
| `DB_USER`, `DB_PASS`, `DB_NAME` | `postgres`, `postgres`, `cashapp`, PostgreSQL initialization |
| `DATABASE_URL` | `postgres://postgres:postgres@db:5432/cashapp?sslmode=disable` for Ledger and Goose. Keep it in sync with the database credentials |
| `POSTGRES_PORT` | `15434`, PostgreSQL port on the host |
| `REDIS_ADDR`, `REDIS_PORT` | `redis:6379` in Compose, `16381` on the host |
| `REDIS_DB`, `REDIS_PASSWORD` | `0`, empty |
| `REQUEST_TIMEOUT` | `2s`, HTTP request and downstream RPC deadline |
| `STARTUP_TIMEOUT` | `5s`, Ledger connection initialization and Gateway's first health check |
| `SHUTDOWN_TIMEOUT` | `5s`, maximum application drain time |
| `HW12_SUBNET` | `10.77.12.0/24`, Compose network |

When running the binaries on the host, export the settings in their terminal.
Use `127.0.0.1:15434` in Ledger's database URL, `127.0.0.1:16381` for Redis,
and `localhost:50051` for Gateway's Ledger address. Compose uses plaintext gRPC
on its private network.

## Build, test and generate

`make build` uses Go 1.27 or later and writes both binaries into `hw-12/bin/`.
`make test` runs `go test ./...` in each module. Ledger's optional integration
tests require a migrated database whose name ends in `_test`:
set `TEST_DATABASE_URL` and `REDIS_ADDR`, then run
`go -C hw-12/ledger test -tags=integration ./...`.

The contract is [ledger.proto](../proto/ledger/v1/ledger.proto). Generated
files are committed. To regenerate, install `protoc` (including its standard
imports) and put the Go plugins on your PATH. These versions produced the
committed code with protoc 33.5:

```sh
go install google.golang.org/protobuf/cmd/protoc-gen-go@v1.36.12
go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@v1.6.2
export PATH="$(go env GOPATH)/bin:$PATH"
make proto
```

Each module imports its own generated `ledger/v1` package. Gateway uses its
HTTP response structs so that protobuf's default JSON encoding does not change
the external API.
