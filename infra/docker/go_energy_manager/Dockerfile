# syntax=docker/dockerfile:1.4
FROM golang:1.25 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build go mod download
COPY cmd/energy_manager ./cmd/energy_manager
COPY pkg ./pkg
COPY proto ./proto

COPY third_party/llama.cpp ./third_party/llama.cpp

RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build go build -trimpath -ldflags "-s -w" -o /energy_manager ./cmd/energy_manager

FROM debian:bookworm-slim
COPY --from=build /energy_manager /energy_manager
ENTRYPOINT ["/energy_manager"]
