APP := hw-12
PROTO := ledger/v1/ledger.proto
GO ?= go

.PHONY: build test proto migrate-up migrate-down compose-up compose-down logs

build:
	$(GO) -C $(APP)/ledger build -o ../bin/ledger ./cmd/ledger
	$(GO) -C $(APP)/gateway build -o ../bin/gateway .

test:
	$(GO) -C $(APP)/ledger test ./...
	$(GO) -C $(APP)/gateway test ./...

proto:
	protoc -I proto --go_out=$(APP)/ledger --go_opt=paths=source_relative --go-grpc_out=$(APP)/ledger --go-grpc_opt=paths=source_relative $(PROTO)
	protoc -I proto --go_out=$(APP)/gateway --go_opt=paths=source_relative --go_opt=M$(PROTO)=gateway/ledger/v1 --go-grpc_out=$(APP)/gateway --go-grpc_opt=paths=source_relative --go-grpc_opt=M$(PROTO)=gateway/ledger/v1 $(PROTO)

migrate-up migrate-down:
	docker compose up -d --wait db
	docker compose run --build --rm migrate $(patsubst migrate-%,%,$@)

compose-up:
	docker compose up -d --build --wait gateway

compose-down:
	docker compose down

logs:
	docker compose logs -f gateway ledger db
