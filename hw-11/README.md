# Homework 11: Running Gateway in Docker

Gateway serves the homework 10 API on port 8080. Docker Compose starts Gateway,
PostgreSQL and Redis. Gateway imports Ledger as a Go library and uses Redis for
the report cache.

## Run

Run the following commands from `hw-11`. You need Docker with Compose and the
Goose CLI. To install Goose using Go, run
`go install github.com/pressly/goose/v3/cmd/goose@v3.29.0` and add Go's bin
directory to your PATH.

1. Start PostgreSQL and wait for its health check.

   ```sh
   docker compose up -d --wait db
   ```

2. Apply the migrations from the host. This command works in Bash and PowerShell
   with the default credentials and published port.

   ```sh
   goose -dir ./ledger/migrations postgres "postgres://postgres:postgres@127.0.0.1:15433/cashapp?sslmode=disable" up
   ```

3. Build and start Gateway. Compose starts Redis and waits for both dependencies
   to become healthy. The Gateway health check runs `wget` against its own
   `/ping` endpoint.

   ```sh
   docker compose up -d --build --wait gateway
   docker compose ps
   docker compose exec gateway wget -qO- http://127.0.0.1:8080/ping
   ```

   All three services should show `healthy`. The last command prints
   `{"message":"pong"}`.

4. Stop the stack with `docker compose down`. The named `postgres_data` volume
   retains budgets and expenses for the next run.

The repository root also has a Compose file that includes this stack. The Goose
and Docker build paths above and below are relative to `hw-11`.

## Check the API

Run these commands from the host in Bash (use `curl.exe` for the ping in
Windows PowerShell). Use a fresh category or database when repeating the example.

```sh
api=http://localhost:8080
curl -i "$api/ping"

curl -i "$api/api/budgets" -H 'Content-Type: application/json' \
  -d '{"Category":"food","Limit":100}'
curl -i "$api/api/budgets"

curl -i "$api/api/transactions" -H 'Content-Type: application/json' \
  -d '{"Category":"food","Amount":25,"Date":"2026-12-02"}'
curl -i "$api/api/transactions"

curl -i "$api/api/transactions/bulk?workers=2" -H 'Content-Type: application/json' \
  -d '[{"Category":"food","Amount":10,"Date":"2026-12-02"},{"Category":"food","Amount":0,"Date":"2026-12-02"}]'

curl -i "$api/api/reports/summary?from=2026-12-02&to=2026-12-02"
```

Both single POSTs return 201. The GETs return 200. On a fresh database the bulk
response counts one accepted and one rejected item (index 1), and the report
returns `{"food":35}`. Reports are cached for 30 seconds.

## Build the images and run Gateway directly

```sh
docker build -t hw11-gateway -f gateway/Dockerfile .
docker build -t hw11-ledger ./ledger
```

Gateway's build context is `hw-11` because its `go.mod` contains
`replace ledger => ../ledger`. The Go stage downloads the modules and builds
with `CGO_ENABLED=0` and `-ldflags="-s -w"`. The Alpine runner contains the
binary and provides `wget` for the health check. Ledger's separate build compiles
the library into `/ledger.a` and copies it into a scratch image. It has no
standalone command in this homework.

To try `docker run` with the default settings, apply the migrations as above.
Use Bash for the commands below. Stop the Compose Gateway to free port 8080.

```sh
docker compose stop gateway
docker compose up -d --wait db redis
docker run -d --rm --name hw11-gateway-manual --network mipt-go-hw11_default \
  -p 8080:8080 -e DB_HOST=db -e REDIS_ADDR=redis:6379 hw11-gateway
curl http://localhost:8080/ping
docker exec hw11-gateway-manual wget -qO- http://127.0.0.1:8080/ping
docker stop hw11-gateway-manual
```

## Configuration

Compose works with the defaults below. To override them, copy `.env.example`
to `.env` in `hw-11`. If you change the database credentials or published port,
update the host Goose URL too.

| Setting | Default | Used by |
| --- | --- | --- |
| `DB_USER`, `DB_PASS`, `DB_NAME` | `postgres`, `postgres`, `cashapp` | Gateway and PostgreSQL (`POSTGRES_USER`, `POSTGRES_PASSWORD`, `POSTGRES_DB`) |
| `POSTGRES_PORT` | `15433` | Host access for Goose |
| `DB_HOST`, `DB_PORT` | `db`, `5432` inside Compose | Gateway connects using the database service name |
| `REDIS_ADDR` | `redis:6379` inside Compose | Gateway's report cache |
| `REDIS_PORT` | `16380` | Redis port on the host |
| `REDIS_DB`, `REDIS_PASSWORD` | `0`, empty | Redis database number and optional password |
| `REQUEST_TIMEOUT` | `2s` | Gateway request deadline |
| `HW11_SUBNET` | `10.77.11.0/24` | Compose network subnet |

A manually supplied `DATABASE_URL` takes precedence over the separate DB settings
in the Go application. From inside the Compose network, the default equivalent is
`postgres://postgres:postgres@db:5432/cashapp?sslmode=disable`.

## Tests

Run `go test ./...` in each of `gateway` and `ledger`. Ledger's integration
tests also need Redis and a dedicated, migrated PostgreSQL database whose name
ends in `_test`. Set `TEST_DATABASE_URL` to that database's host URL,
`REDIS_ADDR=127.0.0.1:16380` and `REDIS_DB=1`, then run
`go test -tags=integration ./...` in `ledger`.
