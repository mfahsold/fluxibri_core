# syntax=docker/dockerfile:1.4
# SPDX-FileCopyrightText: 2025 The Fluxibri Authors
# SPDX-License-Identifier: AGPL-3.0-or-later

# Dockerfile for embed_server - gRPC embedding service with ONNX Runtime
# Purpose: Generate vector embeddings for semantic search and RAG
# Architecture: Multi-arch (arm64/amd64) with ONNX Runtime 1.22.0

FROM golang:1.25 AS build
WORKDIR /src

# Copy Go modules first for better caching
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build go mod download

# Copy source code
COPY cmd ./cmd
COPY pkg ./pkg
COPY internal ./internal
COPY proto ./proto

# Build embed_server with required tags
# Tags: embed_grpc (gRPC client), onnx (ONNX Runtime backend)
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=1 go build \
    -tags "embed_grpc,onnx" \
    -ldflags "-w -s" \
    -o /usr/local/bin/embed_server \
    ./cmd/embed_server

# Runtime stage - debian slim with ONNX Runtime support
FROM debian:12-slim

# Environment variable defaults for embedding configuration
# Docker Compose will override these with actual values from env_file
ENV EMBED_GRPC_ADDR="" \
    EMBED_INSECURE="0" \
    EMBED_ONNX_MODEL="/models/embeddings/all-MiniLM-L6-v2_quantized.onnx" \
    LD_LIBRARY_PATH="/usr/local/lib:/usr/lib/aarch64-linux-gnu:/lib/aarch64-linux-gnu"

# Install runtime dependencies
RUN apt-get update && \
    apt-get install -y --no-install-recommends \
    ca-certificates \
    curl \
    && rm -rf /var/lib/apt/lists/*

# Copy binary from builder
COPY --from=build /usr/local/bin/embed_server /usr/local/bin/embed_server

# Health check - verify gRPC server is responsive
HEALTHCHECK --interval=30s --timeout=10s --start-period=10s --retries=3 \
    CMD pgrep -f embed_server || exit 1

# Expose gRPC port
EXPOSE 8125

ENTRYPOINT ["/usr/local/bin/embed_server"]
