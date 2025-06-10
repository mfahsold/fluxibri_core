FROM golang:1.22 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/worker_big ./cmd/worker_big
COPY proto ./proto
COPY pkg ./pkg
RUN CGO_ENABLED=1 go build -o /worker_big ./cmd/worker_big

FROM debian:bookworm-slim
COPY --from=build /worker_big /worker_big
ENTRYPOINT ["/worker_big"]
