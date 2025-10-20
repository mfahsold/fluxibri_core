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

# Build stage - use official Go 1.25 image (matches project version)
FROM golang:1.25 AS go-builder
WORKDIR /src

# Copy Go modules first for better caching
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build go mod download

# Copy source code
COPY cmd ./cmd
COPY pkg ./pkg
COPY internal ./internal
COPY proto ./proto

# Pre-build without CGO to verify Go compilation works
# This will be replaced by the CGO build in the next stage
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 \
    go build \
    -tags "embed_grpc" \
    -ldflags "-w -s" \
    -o /tmp/embed_server_nocgo \
    ./cmd/embed_server

# Build stage with ONNX Runtime dependencies from base image
ARG BASE_IMAGE=base
FROM ${BASE_IMAGE} AS build-base
WORKDIR /src

# Copy Go toolchain from official image (includes all necessary tools)
COPY --from=go-builder /usr/local/go /usr/local/go
ENV PATH="/usr/local/go/bin:${PATH}" \
    GOPATH="/go" \
    GOCACHE="/root/.cache/go-build"

# Copy pre-downloaded Go modules from go-builder stage
COPY --from=go-builder /go/pkg/mod /go/pkg/mod

# Copy source code (needed for CGO build with ONNX)
COPY cmd ./cmd
COPY pkg ./pkg
COPY internal ./internal
COPY proto ./proto
COPY go.mod go.sum ./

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
