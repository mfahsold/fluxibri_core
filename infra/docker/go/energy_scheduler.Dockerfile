# syntax=docker/dockerfile:1.4
FROM golang:1.24 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build go mod download
COPY cmd/energy-scheduler ./cmd/energy-scheduler
COPY pkg ./pkg
COPY internal ./internal
COPY products ./products
COPY proto ./proto
RUN --mount=type=cache,target=/go/pkg/mod \
    CGO_ENABLED=0 GOCACHE=/tmp/gocache go build -a -trimpath -ldflags "-s -w" -o /usr/local/bin/energy-scheduler ./cmd/energy-scheduler

FROM gcr.io/distroless/base-debian12

ENV KUBECONFIG=""

COPY --from=build /usr/local/bin/energy-scheduler /usr/local/bin/energy-scheduler
ENTRYPOINT ["/usr/local/bin/energy-scheduler"]
