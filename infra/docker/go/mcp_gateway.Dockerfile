# SPDX-FileCopyrightText: 2025 The Fluxibri Authors
#
# SPDX-License-Identifier: AGPL-3.0-or-later

# Build stage
FROM golang:1.25-bookworm AS builder

WORKDIR /build

# Copy go mod files
COPY go.mod go.sum ./
RUN go mod download

# Copy source code
COPY . .

# Build the binary
RUN CGO_ENABLED=0 GOOS=linux go build \
    -ldflags="-w -s" \
    -o /mcp_gateway \
    ./cmd/mcp_gateway

# Runtime stage
FROM debian:bookworm-slim

# Install curl for healthcheck
RUN apt-get update && \
    apt-get install -y --no-install-recommends \
    curl \
    ca-certificates && \
    rm -rf /var/lib/apt/lists/*

WORKDIR /app

# Copy binary from builder
COPY --from=builder /mcp_gateway /usr/local/bin/mcp_gateway

# Expose MCP gateway port
EXPOSE 8200

# Run as non-root user
RUN useradd -m -u 1000 fluxibri && \
    chown -R fluxibri:fluxibri /app
USER fluxibri

ENTRYPOINT ["/usr/local/bin/mcp_gateway"]
