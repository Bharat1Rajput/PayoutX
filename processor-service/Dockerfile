# ---------- Builder ----------
FROM golang:1.25.3 AS builder

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY processor-service ./processor-service

RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /processor-service ./processor-service/cmd

# ---------- Runtime ----------
FROM alpine:3.20

COPY --from=builder /processor-service /processor-service

CMD ["/processor-service"]
