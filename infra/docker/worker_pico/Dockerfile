# SPDX-FileCopyrightText: 2025 The Fluxibri Authors
# SPDX-License-Identifier: AGPL-3.0-or-later

# Dockerfile for worker_pico - ultra-low latency latent space operations
# Purpose: CPU-only k-NN hops, panel building, JL projection, clustering
# Architecture: ARM64-optimized (Snapdragon X Elite, Raspberry Pi 5)

ARG BASE_IMAGE=localhost:5000/fluxibri-base:latest

FROM ${BASE_IMAGE} AS builder

WORKDIR /build

# Copy Go modules first for better caching
COPY go.mod go.sum go.work go.work.sum ./
RUN go mod download

# Copy source code
COPY cmd/ ./cmd/
COPY pkg/ ./pkg/
COPY internal/ ./internal/
COPY proto/ ./proto/

# Build worker_pico with all required tags
# Tags: llama (for llama.cpp integration), embed_grpc (for gRPC embedding client)
RUN CGO_ENABLED=1 go build \
    -tags "llama,embed_grpc" \
    -ldflags "-w -s" \
    -o /tmp/worker_pico \
    ./cmd/worker_pico

# Final stage
FROM ${BASE_IMAGE}

# Install runtime dependencies
RUN apt-get update && apt-get install -y \
    grpc-health-probe \
    curl \
    && rm -rf /var/lib/apt/lists/*

# Copy binary from builder
COPY --from=builder /tmp/worker_pico /usr/local/bin/worker_pico

# Health check
HEALTHCHECK --interval=30s --timeout=10s --start-period=5s --retries=3 \
    CMD pgrep -f worker_pico || exit 1

# Default command (can be overridden in docker-compose)
ENTRYPOINT ["/usr/local/bin/worker_pico"]
CMD ["--insecure"]
