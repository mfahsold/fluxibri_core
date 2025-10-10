# SPDX-FileCopyrightText: 2025 The Fluxibri Authors
# SPDX-License-Identifier: AGPL-3.0-or-later

# Shared base for all worker images - DRY principle
# This eliminates duplication across worker_small, worker_big, worker_pico, worker_micro
# Each worker just specifies: WORKER_CMD and optional GPU libraries

# Build stage - common Go build environment with llama.cpp
FROM golang:1.25 AS gobuild

# Accept build args
ARG WORKER_CMD
ARG ENABLE_GPU=false
ARG EXTRA_RUNTIME_PACKAGES=""

WORKDIR /src

# Install optional GPU libraries if enabled
RUN if [ "$ENABLE_GPU" = "true" ]; then \
    apt-get update && apt-get install -y --no-install-recommends \
        libvulkan1 libvulkan-dev \
        ocl-icd-libopencl1 ocl-icd-opencl-dev \
    && rm -rf /var/lib/apt/lists/*; \
    fi

# Copy llama.cpp build artifacts
COPY --from=llama-build /src/third_party/llama.cpp /src/third_party/llama.cpp
COPY --from=llama-build /src/build/libllama*.a /src/build/
COPY --from=llama-build /src/build/libggml*.a /src/build/
COPY --from=llama-build /usr/lib/libcurl*.so* /usr/lib/
COPY --from=llama-build /usr/lib/*/libcurl*.so* /usr/lib/

# Setup pkg-config for llama
RUN --mount=type=bind,from=llama-build,src=/src/third_party/llama.cpp/build,target=/mnt/llama,ro \
    mkdir -p /usr/local/lib/pkgconfig && \
    if pc=$(find /mnt/llama -maxdepth 4 -path '*/install/lib/pkgconfig/llama.pc' -print -quit); then \
        cp "$pc" /usr/local/lib/pkgconfig/llama.pc; \
    else \
        printf '%s\n' 'prefix=/src' \
                       'libdir=${prefix}/build' \
                       'includedir=${prefix}/third_party/llama.cpp' \
                       '' \
                       'Name: llama' \
                       'Description: llama.cpp' \
                       'Version: 1.0' \
                       'Libs: -L${libdir} -Wl,--start-group -lllama -lggml -lggml-base -lggml-cpu -Wl,--end-group -lcurl -lgomp -lstdc++ -lm -lpthread -ldl' \
                       'Cflags: -I${includedir} -I${includedir}/common -I${includedir}/ggml/include' \
            > /usr/local/lib/pkgconfig/llama.pc; \
    fi

# Set CGO environment
ENV CGO_ENABLED=1 \
    PKG_CONFIG_PATH="/usr/local/lib/pkgconfig:${PKG_CONFIG_PATH}"

# Add GPU libraries to LDFLAGS if enabled
RUN if [ "$ENABLE_GPU" = "true" ]; then \
    echo 'export CGO_LDFLAGS="$CGO_LDFLAGS -lggml-vulkan -lggml-opencl -lvulkan -lOpenCL"' >> /etc/profile.d/gpu.sh; \
    fi

# Download Go dependencies
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    go mod download

# Copy source code
COPY cmd/ ./cmd/
COPY pkg/ ./pkg/
COPY internal/ ./internal/
COPY proto/ ./proto/

# Build the worker binary
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    if [ -z "$WORKER_CMD" ]; then echo "ERROR: WORKER_CMD not set" && exit 1; fi && \
    go build -tags llama -trimpath -ldflags "-s -w" -o /usr/local/bin/worker ./cmd/${WORKER_CMD}

# Runtime stage - slim Python base with minimal dependencies
FROM python:3.13-slim AS runtime

ARG ENABLE_GPU=false
ARG EXTRA_RUNTIME_PACKAGES=""

# Install runtime libraries
RUN apt-get update && apt-get install -y --no-install-recommends \
    libgomp1 \
    curl \
    $(if [ "$ENABLE_GPU" = "true" ]; then echo "libvulkan1 ocl-icd-libopencl1"; fi) \
    $(if [ -n "$EXTRA_RUNTIME_PACKAGES" ]; then echo "$EXTRA_RUNTIME_PACKAGES"; fi) \
    && rm -rf /var/lib/apt/lists/*

WORKDIR /app

# Copy Python dependencies from base (if provided via build context)
COPY --from=base /usr/local /usr/local
COPY --from=base /usr/lib/libfaiss* /usr/lib/
COPY --from=base /usr/lib/*/libfaiss* /usr/lib/
COPY --from=base /usr/include/faiss /usr/include/faiss

# Copy curl libraries
COPY --from=llama-build /usr/lib/libcurl*.so* /usr/lib/
COPY --from=llama-build /usr/lib/*/libcurl*.so* /usr/lib/

# Copy llama libraries (static libs for CGO linking)
COPY --from=llama-build /src/build/libllama*.a /usr/local/lib/
COPY --from=llama-build /src/build/libggml*.a /usr/local/lib/

# Copy worker binary
COPY --from=gobuild /usr/local/bin/worker /usr/local/bin/worker

# Default environment
ENV PYTHONUNBUFFERED=1 \
    REDIS_URL=redis://redis:6379/0

# Health check
HEALTHCHECK --interval=30s --timeout=10s --start-period=5s --retries=3 \
    CMD pgrep -f worker || exit 1

ENTRYPOINT ["/usr/local/bin/worker"]
CMD ["--insecure"]
