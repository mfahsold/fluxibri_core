# syntax=docker/dockerfile:1.4
FROM golang:1.25 AS build
WORKDIR /src

# Build args for tag detection
ARG EMBED_GRPC_ADDR
ENV EMBED_GRPC_ADDR=${EMBED_GRPC_ADDR}

COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build go mod download
COPY cmd ./cmd
COPY pkg ./pkg
COPY proto ./proto
RUN --mount=type=cache,target=/go/pkg/mod \
    GO_TAGS="$(go run ./cmd/build_tags | tr -d '\n')" && \
        echo "Detected build tags: $GO_TAGS" && \
        if [ -n "$GO_TAGS" ]; then \
            CGO_ENABLED=0 GOCACHE=/tmp/gocache go build -a -trimpath -tags "$GO_TAGS,embed_grpc" -ldflags "-s -w" -o /usr/local/bin/retriever ./cmd/retriever; \
        else \
            CGO_ENABLED=0 GOCACHE=/tmp/gocache go build -a -trimpath -tags "embed_grpc" -ldflags "-s -w" -o /usr/local/bin/retriever ./cmd/retriever; \
        fi

# Download grpc-health-probe for health checks
FROM build AS healthprobe
RUN GRPC_HEALTH_PROBE_VERSION=v0.4.25 && \
    wget -qO/bin/grpc_health_probe https://github.com/grpc-ecosystem/grpc-health-probe/releases/download/${GRPC_HEALTH_PROBE_VERSION}/grpc_health_probe-linux-$(dpkg --print-architecture) && \
    chmod +x /bin/grpc_health_probe

FROM debian:12-slim

# Environment variable defaults for critical embedding configuration
# These serve as fallbacks when .env.runtime doesn't propagate correctly
# Docker Compose will override these with actual values from env_file
ENV EMBED_GRPC_ADDR="" \
    EMBED_INSECURE="0" \
    WARP_EMBED_ENDPOINT="http://localhost:8125"

RUN apt-get update && \
    apt-get install -y --no-install-recommends ca-certificates ffmpeg && \
    rm -rf /var/lib/apt/lists/*
COPY --from=build /usr/local/bin/retriever /usr/local/bin/retriever
COPY --from=healthprobe /bin/grpc_health_probe /bin/grpc_health_probe
ENTRYPOINT ["/usr/local/bin/retriever"]
