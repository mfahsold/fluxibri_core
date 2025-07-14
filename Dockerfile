# ---------- build stage -------------------------------------------------
ARG BASE_IMAGE=fluxibri-base:latest
FROM ${BASE_IMAGE} AS build
WORKDIR /app

# Copy sources
COPY ./scripts ./scripts
COPY ./proto ./proto
COPY ./docs ./docs

# build Go orchestrator binary
FROM golang:1.24 AS gobuild
WORKDIR /src
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/root/.cache/go-build \
    --mount=type=cache,target=/go/pkg/mod \
    go mod download
COPY cmd/orchestrator ./cmd/orchestrator
COPY pkg ./pkg
COPY proto ./proto
RUN --mount=type=cache,target=/root/.cache/go-build \
    --mount=type=cache,target=/go/pkg/mod \
    CGO_ENABLED=0 go build -ldflags="-s -w" -trimpath -o /usr/local/bin/orchestrator ./cmd/orchestrator

# ---------- runtime stage ----------------------------------------------
FROM python:3.13-slim
WORKDIR /app
COPY --from=build /usr/local /usr/local
COPY --from=build /app /app
COPY --from=gobuild /usr/local/bin/orchestrator /usr/local/bin/orchestrator
ENV PYTHONUNBUFFERED=1  \
    REDIS_URL=redis://redis:6379/0

ENTRYPOINT ["/usr/local/bin/orchestrator"]
