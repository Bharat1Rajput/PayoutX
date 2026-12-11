# ---------- Builder ----------
FROM golang:1.26.0 AS builder

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY proto ./proto
COPY payout-service ./payout-service

RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /payout-service ./payout-service/cmd/server

# ---------- Runtime ----------
FROM alpine:3.20

COPY --from=builder /payout-service /payout-service
COPY --from=builder /app/payout-service/migrations /app/migrations

EXPOSE 8080

CMD ["/payout-service"]
