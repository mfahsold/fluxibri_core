FROM golang:1.24 AS build
WORKDIR /src
RUN apt-get update && apt-get install -y git build-essential cmake && \
    git clone https://github.com/ggerganov/llama.cpp.git /src/llama.cpp && \
    make -C /src/llama.cpp clean && \
    make -C /src/llama.cpp libbinding.a && \
    mkdir -p /src/build && mv /src/llama.cpp/libbinding.a /src/build/
ENV CGO_ENABLED=1
ENV CGO_CFLAGS=-I/src/llama.cpp
ENV CGO_LDFLAGS="-L/src/build -lbinding"
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/worker_big ./cmd/worker_big
COPY proto ./proto
COPY pkg ./pkg
RUN go build -o /worker_big ./cmd/worker_big

FROM debian:bookworm-slim
COPY --from=build /worker_big /worker_big
COPY --from=build /src/build/libbinding.a /usr/local/lib/libbinding.a
ENTRYPOINT ["/worker_big"]
