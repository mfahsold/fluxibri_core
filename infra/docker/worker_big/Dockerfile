ARG BASE_IMAGE=fluxibri-base:latest
FROM ${BASE_IMAGE} AS build
WORKDIR /app

# Copy sources
COPY ./scripts ./scripts
COPY ./proto ./proto
COPY ./docs ./docs

# build Go worker binary
FROM golang:1.24 AS gobuild
WORKDIR /src
# use the vendored sources and build libllama.a inside the image
COPY third_party/llama.cpp /src/third_party/llama.cpp
# ensure stale host-built library is not reused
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
COPY cmd/worker_big ./cmd/worker_big
COPY proto ./proto
COPY pkg ./pkg
RUN go build -o /usr/local/bin/worker_big ./cmd/worker_big

# ---------- runtime stage ----------------------------------------------
FROM python:3.13-slim
WORKDIR /app
COPY --from=build /usr/local /usr/local
COPY --from=build /usr/lib/libfaiss* /usr/lib/
COPY --from=build /usr/lib/*/libfaiss* /usr/lib/
COPY --from=build /usr/include/faiss /usr/include/faiss
COPY --from=gobuild /usr/lib/libcurl*.so* /usr/lib/ || true
COPY --from=gobuild /usr/lib/*/libcurl*.so* /usr/lib/ || true
COPY --from=build /app /app
COPY --from=gobuild /src/build/libllama.a /usr/local/lib/libllama.a
COPY --from=gobuild /usr/local/bin/worker_big /usr/local/bin/worker_big
ENV PYTHONUNBUFFERED=1  \
    REDIS_URL=redis://redis:6379/0

ENTRYPOINT ["/usr/local/bin/worker_big"]
