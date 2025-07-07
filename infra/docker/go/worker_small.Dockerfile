FROM golang:1.24 AS build
WORKDIR /src
COPY third_party/llama.cpp /src/third_party/llama.cpp
RUN apt-get update && apt-get install -y build-essential cmake libcurl4-openssl-dev pkg-config && \
    cmake -S /src/third_party/llama.cpp -B /src/third_party/llama.cpp/build/$TARGETARCH -DLLAMA_BUILD_TESTS=OFF -DBUILD_SHARED_LIBS=OFF -DLLAMA_BUILD_COMMON=ON -DLLAMA_CURL=ON && \
    cmake --build /src/third_party/llama.cpp/build/$TARGETARCH --config Release && \
    mkdir -p /src/build && \
    sh -c 'lib=$(find /src/third_party/llama.cpp/build/$TARGETARCH -name "libllama.*" | head -n1); cp "$lib" /src/build/'
ENV CGO_ENABLED=1 \
    CGO_CFLAGS="-I/src/third_party/llama.cpp" \
    CGO_LDFLAGS="-L/src/build -lllama -lcurl"
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/worker_small ./cmd/worker_small
COPY pkg ./pkg
COPY proto ./proto
RUN go build -o /usr/local/bin/worker_small ./cmd/worker_small

FROM gcr.io/distroless/base-debian12
COPY --from=build /usr/local/bin/worker_small /usr/local/bin/worker_small
COPY --from=build /usr/lib/libcurl*.so* /usr/lib/ || true
COPY --from=build /usr/lib/*/libcurl*.so* /usr/lib/ || true
COPY --from=build /src/build/libllama.a /usr/local/lib/libllama.a
ENTRYPOINT ["/usr/local/bin/worker_small"]
