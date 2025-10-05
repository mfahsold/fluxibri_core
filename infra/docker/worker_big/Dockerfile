ARG BASE_IMAGE=localhost:5000/fluxibri-base:latest
FROM ${BASE_IMAGE} AS build
WORKDIR /app

# Copy sources
COPY ./scripts ./scripts
COPY ./proto ./proto

# build Go worker binary
# syntax=docker/dockerfile:1.4
FROM golang:1.25 AS gobuild
WORKDIR /src
COPY --from=llama-build /src/third_party/llama.cpp /src/third_party/llama.cpp
COPY --from=llama-build /src/build/libllama*.a /src/build/
COPY --from=llama-build /src/build/libggml*.a /src/build/
COPY --from=llama-build /usr/lib/libcurl*.so* /usr/lib/
COPY --from=llama-build /usr/lib/*/libcurl*.so* /usr/lib/
ENV CGO_ENABLED=1 \
    CGO_CFLAGS="-I/src/third_party/llama.cpp" \
    CGO_LDFLAGS="-L/src/build -lllama -lggml -lggml-base -lggml-cpu -lcurl -lgomp -lstdc++ -lm -lpthread -ldl"
ENV PKG_CONFIG_PATH=/usr/lib/pkgconfig
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build go mod download
COPY cmd/worker_big ./cmd/worker_big
COPY proto ./proto
COPY pkg ./pkg
RUN mkdir -p /usr/lib/pkgconfig && cat <<'EOF' >/usr/lib/pkgconfig/llama.pc
prefix=/src
libdir=${prefix}/build
includedir=${prefix}/third_party/llama.cpp

Name: llama
Description: Fluxibri llama static library
Version: 0
Libs: -L${libdir} -lllama -lggml -lggml-base -lggml-cpu -lcurl -lgomp -lstdc++ -lm -lpthread -ldl
Cflags: -I${includedir}/include -I${includedir}/common -I${includedir}/ggml/include
EOF
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    go build -trimpath -tags llama -ldflags "-s -w" -o /usr/local/bin/worker_big ./cmd/worker_big

# ---------- runtime stage ----------------------------------------------
FROM python:3.13-slim
RUN apt-get update && apt-get install -y --no-install-recommends libgomp1 && rm -rf /var/lib/apt/lists/*
WORKDIR /app
COPY --from=build /usr/local /usr/local
COPY --from=build /usr/lib/libfaiss* /usr/lib/
COPY --from=build /usr/lib/*/libfaiss* /usr/lib/
COPY --from=build /usr/include/faiss /usr/include/faiss
COPY --from=build /app /app
COPY --from=llama-build /usr/lib/libcurl*.so* /usr/lib/
COPY --from=llama-build /usr/lib/*/libcurl*.so* /usr/lib/
COPY --from=llama-build /src/build/libllama*.a /usr/local/lib/
COPY --from=llama-build /src/build/libggml*.a /usr/local/lib/
COPY --from=gobuild /usr/local/bin/worker_big /usr/local/bin/worker_big
ENV PYTHONUNBUFFERED=1  \
    REDIS_URL=redis://redis:6379/0

ENTRYPOINT ["/usr/local/bin/worker_big"]
