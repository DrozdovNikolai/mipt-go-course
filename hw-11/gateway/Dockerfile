FROM golang:1.27-alpine AS builder
WORKDIR /src/gateway
COPY gateway/go.mod gateway/go.sum ./
COPY ledger/go.mod ledger/go.sum ../ledger/
RUN go mod download
COPY ledger/ ../ledger/
COPY gateway/ ./
RUN CGO_ENABLED=0 go build -ldflags="-s -w" -o /out/gateway .

FROM alpine:3.23 AS runner
WORKDIR /app
COPY --from=builder /out/gateway ./gateway
EXPOSE 8080
CMD ["./gateway"]
