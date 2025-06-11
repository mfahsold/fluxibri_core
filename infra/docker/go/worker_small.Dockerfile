FROM golang:1.24 AS build
WORKDIR /src
RUN apt-get update && apt-get install -y git && \
    git clone https://github.com/ggerganov/llama.cpp.git /src/llama.cpp
ENV CGO_ENABLED=1
ENV CGO_CFLAGS="-I/src/llama.cpp"
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/worker_small ./cmd/worker_small
COPY pkg ./pkg
COPY proto ./proto
RUN go build -o /usr/local/bin/worker_small ./cmd/worker_small

FROM gcr.io/distroless/base-debian12
COPY --from=build /usr/local/bin/worker_small /usr/local/bin/worker_small
ENTRYPOINT ["/usr/local/bin/worker_small"]
