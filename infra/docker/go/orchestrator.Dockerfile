# syntax=docker/dockerfile:1.4
FROM golang:1.25 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build go mod download
COPY cmd/orchestrator ./cmd/orchestrator
COPY cmd/build_tags ./cmd/build_tags
COPY pkg ./pkg
COPY proto ./proto
RUN --mount=type=cache,target=/go/pkg/mod \
    GO_TAGS="$(go run ./cmd/build_tags | tr -d '\n')" && \
        echo "Detected build tags: $GO_TAGS" && \
        if [ -n "$GO_TAGS" ]; then \
            CGO_ENABLED=0 GOCACHE=/tmp/gocache go build -a -trimpath -tags "$GO_TAGS,embed_grpc" -ldflags "-s -w" -o /usr/local/bin/orchestrator ./cmd/orchestrator; \
        else \
            CGO_ENABLED=0 GOCACHE=/tmp/gocache go build -a -trimpath -tags "embed_grpc" -ldflags "-s -w" -o /usr/local/bin/orchestrator ./cmd/orchestrator; \
        fi

# Download grpc-health-probe for health checks
FROM build AS healthprobe
RUN GRPC_HEALTH_PROBE_VERSION=v0.4.25 && \
    wget -qO/bin/grpc_health_probe https://github.com/grpc-ecosystem/grpc-health-probe/releases/download/${GRPC_HEALTH_PROBE_VERSION}/grpc_health_probe-linux-$(dpkg --print-architecture) && \
    chmod +x /bin/grpc_health_probe

FROM gcr.io/distroless/base-debian12

# Environment variable defaults for critical embedding configuration
# These serve as fallbacks when .env.runtime doesn't propagate correctly
# Docker Compose will override these with actual values from env_file
ENV EMBED_GRPC_ADDR="" \
    EMBED_INSECURE="0" \
    EMBED_ENDPOINT="http://localhost:8123" \
    REDIS_HOST="localhost" \
    REDIS_PORT="6379" \
    RETRIEVER_ADDR="localhost:9001"

COPY --from=build /usr/local/bin/orchestrator /usr/local/bin/orchestrator
COPY --from=healthprobe /bin/grpc_health_probe /bin/grpc_health_probe
ENTRYPOINT ["/usr/local/bin/orchestrator"]
