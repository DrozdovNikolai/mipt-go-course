FROM golang:1.27-alpine AS builder
WORKDIR /src/ledger
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -buildmode=archive -o /out/ledger.a .

# Ledger is a library linked into Gateway in this homework.
FROM scratch AS runner
COPY --from=builder /out/ledger.a /ledger.a
