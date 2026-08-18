# ============================================================================
# VoteNet 2026 Backend — Multi-Stage Docker Build
# Stage 1: Compile Go binary with CGO disabled for a fully static binary.
# Stage 2: Minimal Alpine runtime with non-root user for security.
# ============================================================================

# ── Build Stage ──────────────────────────────────────────────────────────────
FROM golang:1.24-alpine AS builder

# Install git and ca-certificates for dependency fetching.
RUN apk add --no-cache git ca-certificates

WORKDIR /build

# Copy dependency files first.
COPY go.mod ./

# Copy the entire source tree so go mod tidy can inspect imports.
COPY . .

# Run go mod tidy to generate the go.sum file inside the container.
RUN go mod tidy

# Compile a statically-linked binary with all optimizations.
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
    go build -ldflags="-s -w" -o /build/server ./cmd/server

# ── Runtime Stage ────────────────────────────────────────────────────────────
FROM alpine:3.20

# Install ca-certificates for HTTPS and tzdata for timezone support.
RUN apk add --no-cache ca-certificates tzdata

# Create a non-root user for security.
RUN addgroup -S votenet && adduser -S votenet -G votenet

WORKDIR /app

# Copy the compiled binary from the builder stage.
COPY --from=builder /build/server /app/server

# Set ownership to the non-root user.
RUN chown -R votenet:votenet /app

USER votenet

# Expose the HTTP server port.
EXPOSE 8080

# Health check endpoint.
HEALTHCHECK --interval=10s --timeout=3s --start-period=5s --retries=3 \
    CMD wget -qO- http://localhost:8080/health || exit 1

# Run the server binary.
ENTRYPOINT ["/app/server"]
