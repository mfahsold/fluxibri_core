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
COPY --from=llama-build /src/build/libllama.a /src/build/libllama.a
COPY --from=llama-build /src/build/libggml*.a /src/build/
COPY --from=llama-build /usr/lib/libcurl*.so* /usr/lib/
COPY --from=llama-build /usr/lib/*/libcurl*.so* /usr/lib/
# Copy pkg-config file for llama
RUN mkdir -p /usr/local/lib/pkgconfig
COPY --from=llama-build /src/third_party/llama.cpp/build/arm64/install/lib/pkgconfig/llama.pc /usr/local/lib/pkgconfig/
ENV CGO_ENABLED=1 \
    PKG_CONFIG_PATH="/usr/local/lib/pkgconfig:${PKG_CONFIG_PATH}" \
    CGO_CFLAGS="-I/src/third_party/llama.cpp" \
    CGO_LDFLAGS="-L/src/build -Wl,--start-group -l:libllama.a -l:libggml.a -l:libggml-cpu.a -l:libggml-vulkan.a -l:libggml-opencl.a -l:libggml-base.a -Wl,--end-group -lstdc++ -lvulkan -lOpenCL -lcurl -lm -lpthread -fopenmp -lgomp"
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build go mod download
COPY cmd/worker_small ./cmd/worker_small
COPY pkg ./pkg
COPY internal ./internal
COPY proto ./proto
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build go build -tags llama -trimpath -ldflags "-s -w" -o /usr/local/bin/worker_small ./cmd/worker_small

# ---------- runtime stage ----------------------------------------------
FROM python:3.13-slim
RUN apt-get update && apt-get install -y --no-install-recommends libgomp1 libvulkan1 ocl-icd-libopencl1 && rm -rf /var/lib/apt/lists/*
WORKDIR /app
COPY --from=build /usr/local /usr/local
COPY --from=build /usr/lib/libfaiss* /usr/lib/
COPY --from=build /usr/lib/*/libfaiss* /usr/lib/
COPY --from=build /usr/include/faiss /usr/include/faiss
COPY --from=build /app /app
COPY --from=llama-build /usr/lib/libcurl*.so* /usr/lib/
COPY --from=llama-build /usr/lib/*/libcurl*.so* /usr/lib/
COPY --from=llama-build /src/build/libllama.a /usr/local/lib/libllama.a
COPY --from=gobuild /usr/local/bin/worker_small /usr/local/bin/worker_small
ENV PYTHONUNBUFFERED=1  \
    REDIS_URL=redis://redis:6379/0

ENTRYPOINT ["/usr/local/bin/worker_small"]
