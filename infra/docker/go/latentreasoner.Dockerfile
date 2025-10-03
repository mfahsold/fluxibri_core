# syntax=docker/dockerfile:1.4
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
