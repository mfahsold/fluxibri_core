ARG BASE_IMAGE=localhost:5000/fluxibri-base:latest
FROM ${BASE_IMAGE} AS build
WORKDIR /app

# Copy sources
COPY ./scripts ./scripts
COPY ./proto ./proto

# build Go energy manager binary
# syntax=docker/dockerfile:1.4
FROM golang:1.25 AS gobuild
WORKDIR /src
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build go mod download
COPY proto ./proto
COPY products/energy-scheduler/cmd/energy_manager ./products/energy-scheduler/cmd/energy_manager
COPY pkg ./pkg
COPY products/energy-scheduler/core ./products/energy-scheduler/core
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build go build -trimpath -ldflags "-s -w" -o /usr/local/bin/energy_manager ./products/energy-scheduler/cmd/energy_manager

# ---------- runtime stage ----------------------------------------------
FROM python:3.13-slim
WORKDIR /app
COPY --from=build /usr/local /usr/local
COPY --from=build /usr/lib/libfaiss* /usr/lib/
COPY --from=build /usr/lib/*/libfaiss* /usr/lib/
COPY --from=build /usr/include/faiss /usr/include/faiss
COPY --from=build /app /app
COPY --from=gobuild /usr/local/bin/energy_manager /usr/local/bin/energy_manager
ENV PYTHONUNBUFFERED=1  \
    REDIS_URL=redis://redis:6379/0

ENTRYPOINT ["/usr/local/bin/energy_manager"]
