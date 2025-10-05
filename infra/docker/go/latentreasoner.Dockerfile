# syntax=docker/dockerfile:1.4
FROM golang:1.25 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build go mod download
COPY cmd/latentreasoner ./cmd/latentreasoner
COPY pkg ./pkg
COPY proto ./proto
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o /usr/local/bin/latentreasoner ./cmd/latentreasoner

# Download grpc-health-probe for health checks
FROM build AS healthprobe
RUN GRPC_HEALTH_PROBE_VERSION=v0.4.25 && \
    wget -qO/bin/grpc_health_probe https://github.com/grpc-ecosystem/grpc-health-probe/releases/download/${GRPC_HEALTH_PROBE_VERSION}/grpc_health_probe-linux-$(dpkg --print-architecture) && \
    chmod +x /bin/grpc_health_probe

FROM gcr.io/distroless/base-debian12
COPY --from=build /usr/local/bin/latentreasoner /usr/local/bin/latentreasoner
COPY --from=healthprobe /bin/grpc_health_probe /bin/grpc_health_probe
ENTRYPOINT ["/usr/local/bin/latentreasoner"]er/dockerfile:1.4
FROM golang:1.25 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build go mod download
COPY cmd/latentreasoner ./cmd/latentreasoner
COPY pkg ./pkg
COPY proto ./proto
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build CGO_ENABLED=0 go build -tags latentpb -trimpath -ldflags "-s -w" -o /usr/local/bin/latentreasoner ./cmd/latentreasoner

FROM gcr.io/distroless/base-debian12
COPY --from=build /usr/local/bin/latentreasoner /usr/local/bin/latentreasoner
ENTRYPOINT ["/usr/local/bin/latentreasoner"]
