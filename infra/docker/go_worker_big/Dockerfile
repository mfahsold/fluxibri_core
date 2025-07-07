FROM golang:1.24 AS build
WORKDIR /src
COPY third_party/llama.cpp /src/third_party/llama.cpp
RUN apt-get update && apt-get install -y build-essential cmake && \
    cmake -S /src/third_party/llama.cpp -B /src/third_party/llama.cpp/build/$TARGETARCH -DLLAMA_BUILD_TESTS=OFF -DBUILD_SHARED_LIBS=OFF && \
    cmake --build /src/third_party/llama.cpp/build/$TARGETARCH --config Release && \
    mkdir -p /src/build && \
    sh -c 'lib=$(find /src/third_party/llama.cpp/build/$TARGETARCH -name "libllama.*" | head -n1); cp "$lib" /src/build/'
ENV CGO_ENABLED=1
ENV CGO_CFLAGS=-I/src/third_party/llama.cpp
ENV CGO_LDFLAGS="-L/src/build -lllama"
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/worker_big ./cmd/worker_big
COPY proto ./proto
COPY pkg ./pkg
RUN go build -o /worker_big ./cmd/worker_big

FROM debian:bookworm-slim
COPY --from=build /worker_big /worker_big
COPY --from=build /src/build/libllama.a /usr/local/lib/libllama.a
ENTRYPOINT ["/worker_big"]
