# ---------- Builder ----------
FROM golang:1.25.3 AS builder

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download 

COPY mock-bank ./mock-bank

RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /mock-bank ./mock-bank/cmd

# ---------- Runtime ----------
FROM alpine:3.20

COPY --from=builder /mock-bank /mock-bank

EXPOSE 8081

CMD ["/mock-bank"]
