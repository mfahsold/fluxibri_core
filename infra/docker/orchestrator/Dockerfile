ARG BASE_IMAGE=localhost:5000/fluxibri-base:latest
FROM ${BASE_IMAGE} AS build
WORKDIR /app

# Copy sources
COPY ./scripts ./scripts
COPY ./proto ./proto

# build Go orchestrator binary
# syntax=docker/dockerfile:1.4
FROM golang:1.25 AS gobuild
RUN apt-get update && apt-get install -y pkg-config
WORKDIR /src
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build go mod download
COPY cmd/orchestrator ./cmd/orchestrator
COPY pkg ./pkg
COPY proto ./proto
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build CGO_ENABLED=1 go build -trimpath -ldflags "-s -w" -o /usr/local/bin/orchestrator ./cmd/orchestrator

# ---------- runtime stage ----------------------------------------------
FROM python:3.13-slim
RUN apt-get update && apt-get install -y pkg-config && rm -rf /var/lib/apt/lists/*
WORKDIR /app
COPY --from=build /usr/local /usr/local
COPY --from=build /usr/lib/libfaiss* /usr/lib/
COPY --from=build /usr/lib/*/libfaiss* /usr/lib/
COPY --from=build /usr/include/faiss /usr/include/faiss
COPY --from=build /app /app
COPY --from=gobuild /usr/local/bin/orchestrator /usr/local/bin/orchestrator
# Update dynamic linker cache so the binary can find shared libraries
RUN ldconfig
ENV PYTHONUNBUFFERED=1  \
    REDIS_URL=redis://redis:6379/0

ENTRYPOINT ["/usr/local/bin/orchestrator"]
