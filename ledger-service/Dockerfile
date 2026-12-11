# ---------- Builder ----------
FROM golang:1.26.0 AS builder

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY proto ./proto
COPY ledger-service ./ledger-service

RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /ledger-service ./ledger-service/cmd/server

# ---------- Runtime ----------
FROM alpine:3.20

COPY --from=builder /ledger-service /ledger-service
COPY --from=builder /app/ledger-service/migrations /app/migrations

EXPOSE 50051

CMD ["/ledger-service"]
