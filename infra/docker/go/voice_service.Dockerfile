# syntax=docker/dockerfile:1.4
ARG GO_VERSION=1.25
ARG BUILD_TAGS=""

FROM golang:${GO_VERSION} AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build go mod download
COPY cmd/voice_service ./cmd/voice_service
COPY pkg ./pkg
COPY proto ./proto
# Allow optional tags (e.g., webrtc) via BUILD_TAGS
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=1 go build -trimpath -tags "$BUILD_TAGS" -ldflags "-s -w" -o /usr/local/bin/voice_service ./cmd/voice_service

# Distroless base; add libopus runtime when webrtc tag is used by switching base to debian-slim.
# For simplicity, use debian-slim and install libopus0; small overhead but safe default.
FROM debian:bookworm-slim
RUN apt-get update && apt-get install -y --no-install-recommends libopus0 ca-certificates && rm -rf /var/lib/apt/lists/*
COPY --from=build /usr/local/bin/voice_service /usr/local/bin/voice_service
ENV VOICE_SERVICE_ADDR=0.0.0.0:59052
EXPOSE 59052
ENTRYPOINT ["/usr/local/bin/voice_service"]

