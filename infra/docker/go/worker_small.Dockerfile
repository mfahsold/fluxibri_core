FROM golang:1.24 AS build
WORKDIR /src
COPY third_party/go-llama.cpp /src/third_party/go-llama.cpp
RUN apt-get update && apt-get install -y build-essential cmake && \
    make -C /src/third_party/go-llama.cpp clean && \
    make -C /src/third_party/go-llama.cpp libbinding.a NO_CUDA=1 && \
    mkdir -p /src/build && mv /src/third_party/go-llama.cpp/libbinding.a /src/build/
ENV CGO_ENABLED=1 \
    CGO_CFLAGS="-I/src/third_party/go-llama.cpp/llama.cpp" \
    CGO_LDFLAGS="-L/src/build -lbinding"
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/worker_small ./cmd/worker_small
COPY pkg ./pkg
COPY proto ./proto
RUN go build -o /usr/local/bin/worker_small ./cmd/worker_small

FROM gcr.io/distroless/base-debian12
COPY --from=build /usr/local/bin/worker_small /usr/local/bin/worker_small
COPY --from=build /src/build/libbinding.a /usr/local/lib/libbinding.a
ENTRYPOINT ["/usr/local/bin/worker_small"]
