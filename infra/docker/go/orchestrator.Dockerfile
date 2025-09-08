# syntax=docker/dockerfile:1.4
FROM golang:1.24 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build go mod download
COPY cmd/orchestrator ./cmd/orchestrator
COPY pkg ./pkg
COPY proto ./proto
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o /usr/local/bin/orchestrator ./cmd/orchestrator

FROM gcr.io/distroless/base-debian12
COPY --from=build /usr/local/bin/orchestrator /usr/local/bin/orchestrator
ENTRYPOINT ["/usr/local/bin/orchestrator"]
