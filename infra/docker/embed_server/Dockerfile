# syntax=docker/dockerfile:1.4
# SPDX-FileCopyrightText: 2025 The Fluxibri Authors
# SPDX-License-Identifier: AGPL-3.0-or-later

# Dockerfile for embed_server - gRPC embedding service with ONNX Runtime
# Purpose: Generate vector embeddings for semantic search and RAG
# Architecture: Multi-arch (arm64/amd64) with ONNX Runtime 1.22.0
# 
# DRY Pattern: Uses base image (infra/docker/base/) for dependency consolidation
# - base/ provides: libfaiss-dev, build-essential, cmake, libvulkan, ONNX Runtime
# - This avoids duplication of ONNX installation logic across services
#
# UPDATED 2025-10-20: Use official golang:1.25 image instead of Debian packages
# - Debian Trixie doesn't have golang-1.25 packages yet
# - Multi-stage build: golang:1.25 for compilation, base for runtime

# ARG must be declared BEFORE first FROM to be usable in FROM statements
ARG BASE_IMAGE=base

# Build stage with ONNX Runtime dependencies from base image
# This is our PRIMARY build stage - has both Go toolchain AND ONNX dependencies
FROM ${BASE_IMAGE} AS build-base
WORKDIR /src

# Ensure dynamic linker can find ONNX Runtime libraries from base image
# The base image installs ONNX Runtime to /usr/local/lib, but we need to refresh ldconfig
RUN ldconfig && \
    echo "✅ Verifying ONNX Runtime installation..." && \
    ls -lh /usr/local/lib/libonnxruntime* && \
    ls -lh /usr/local/include/onnxruntime/ && \
    echo "✅ ONNX Runtime found"

# Install Go 1.25 directly from official tarball (DRY - single download, matches project version)
# This avoids Debian package dependency (golang-1.25 not available)
RUN curl -fsSL https://go.dev/dl/go1.25.0.linux-$(dpkg --print-architecture).tar.gz | tar -C /usr/local -xzf - && \
    ln -s /usr/local/go/bin/go /usr/bin/go && \
    ln -s /usr/local/go/bin/gofmt /usr/bin/gofmt
ENV PATH="/usr/local/go/bin:${PATH}" \
    GOPATH="/go" \
    GOCACHE="/root/.cache/go-build" \
    LD_LIBRARY_PATH="/usr/local/lib:${LD_LIBRARY_PATH}"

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
# 
# CGO_ENABLED=1 required for ONNX Runtime bindings
# ONNX Runtime libraries are provided by base image
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=1 \
    CGO_CFLAGS="-I/usr/include -I/usr/local/include" \
    CGO_LDFLAGS="-L/usr/lib -L/usr/local/lib -lonnxruntime" \
    go build \
    -tags "embed_grpc,onnx" \
    -ldflags "-w -s" \
    -o /usr/local/bin/embed_server \
    ./cmd/embed_server

# Runtime stage - reuse base image which already has ONNX Runtime installed
FROM ${BASE_IMAGE}

# Copy binary from builder stage
COPY --from=build-base /usr/local/bin/embed_server /usr/local/bin/embed_server

# Environment variable defaults for embedding configuration
# Docker Compose will override these with actual values from env_file
ENV EMBED_GRPC_ADDR="" \
    EMBED_INSECURE="0" \
    EMBED_ONNX_MODEL="/models/embeddings/all-MiniLM-L6-v2_quantized.onnx"

# Health check - verify gRPC server is responsive
HEALTHCHECK --interval=30s --timeout=10s --start-period=10s --retries=3 \
    CMD pgrep -f embed_server || exit 1

# Expose gRPC port
EXPOSE 8125

ENTRYPOINT ["/usr/local/bin/embed_server"]
