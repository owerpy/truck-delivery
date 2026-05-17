# ══════════════════════════════════════════════════════════════════════════════
# Stage 1: Build
# ══════════════════════════════════════════════════════════════════════════════
FROM golang:1.22-alpine AS builder

RUN apk add --no-cache git ca-certificates tzdata

WORKDIR /build

# Cache dependencies
COPY go.mod go.sum ./
RUN go mod download

# Build
COPY . .
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
    go build -ldflags="-s -w -X main.Version=$(git describe --tags --always 2>/dev/null || echo dev)" \
    -o truck-delivery ./cmd/api

# ══════════════════════════════════════════════════════════════════════════════
# Stage 2: Run (minimal image)
# ══════════════════════════════════════════════════════════════════════════════
FROM alpine:3.19

RUN apk add --no-cache ca-certificates tzdata curl

# Non-root user
RUN addgroup -g 1001 app && adduser -u 1001 -G app -s /bin/sh -D app

WORKDIR /app
RUN chown -R app:app /app

COPY --from=builder --chown=app:app /build/truck-delivery .
COPY --from=builder --chown=app:app /build/migrations ./migrations

USER app

EXPOSE 8080

HEALTHCHECK --interval=30s --timeout=5s --start-period=15s --retries=3 \
  CMD curl -sf http://localhost:8080/health || exit 1

CMD ["./truck-delivery"]
