# syntax=docker/dockerfile:1.4
FROM golang:1.24 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build go mod download
COPY pkg ./pkg
COPY proto ./proto
COPY cmd/context_builder ./cmd/context_builder
COPY pkg ./pkg
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build go build -trimpath -ldflags "-s -w" -o /context_builder ./cmd/context_builder

FROM debian:bookworm-slim
COPY --from=build /context_builder /context_builder
ENTRYPOINT ["/context_builder"]
