FROM golang:1.24 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/worker_small ./cmd/worker_small
COPY pkg ./pkg
COPY proto ./proto
RUN CGO_ENABLED=0 go build -o /usr/local/bin/worker_big ./cmd/worker_small

FROM gcr.io/distroless/base-debian12
COPY --from=build /usr/local/bin/worker_big /usr/local/bin/worker_big
ENTRYPOINT ["/usr/local/bin/worker_big"]
