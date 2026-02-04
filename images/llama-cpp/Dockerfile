# =============================================================================
# llama.cpp Multi-Arch Build (AMD64 + ARM64)
# =============================================================================
# Fixes upstream ARM64 bug (Issue #13891) by building from source
# Supports: CPU, ROCm (AMD), CUDA (NVIDIA/Jetson)
# =============================================================================

# Build arguments
ARG LLAMA_CPP_VERSION=b7921
ARG TARGETARCH

# -----------------------------------------------------------------------------
# Stage 1: Build llama.cpp from source
# -----------------------------------------------------------------------------
FROM ubuntu:22.04 AS builder

ARG LLAMA_CPP_VERSION
ARG TARGETARCH

# Install build dependencies (including libcurl-dev for model downloads)
RUN apt-get update && apt-get install -y \
    build-essential \
    cmake \
    git \
    curl \
    libcurl4-openssl-dev \
    pkg-config \
    && rm -rf /var/lib/apt/lists/*

# Clone llama.cpp at specified version
WORKDIR /build
RUN git clone --depth 1 --branch ${LLAMA_CPP_VERSION} \
    https://github.com/ggerganov/llama.cpp.git

WORKDIR /build/llama.cpp

# Build with CPU optimizations
# ARM64: NEON enabled by default
# AMD64: AVX2/AVX-512 auto-detected
# LLAMA_CURL=ON: Enable model downloads from HuggingFace
RUN cmake -B build \
    -DLLAMA_BUILD_SERVER=ON \
    -DLLAMA_NATIVE=OFF \
    -DLLAMA_CURL=ON \
    -DCMAKE_BUILD_TYPE=Release \
    && cmake --build build --target llama-server -j$(nproc)

# -----------------------------------------------------------------------------
# Stage 2: Runtime image
# -----------------------------------------------------------------------------
FROM ubuntu:22.04 AS runtime

# Install runtime dependencies (including libcurl for model downloads)
RUN apt-get update && apt-get install -y \
    libgomp1 \
    curl \
    libcurl4 \
    ca-certificates \
    && rm -rf /var/lib/apt/lists/*

# Copy llama-server binary and shared libraries
COPY --from=builder /build/llama.cpp/build/bin/llama-server /app/llama-server
COPY --from=builder /build/llama.cpp/build/bin/*.so* /usr/lib/

# Update library cache
RUN if [ "$(dpkg --print-architecture)" != "arm64" ]; then ldconfig; fi

# Create non-root user
RUN useradd -m -u 1000 llama
RUN mkdir -p /models && chown llama:llama /models

WORKDIR /app
USER llama

# Expose server port
EXPOSE 8080

# Health check
HEALTHCHECK --interval=30s --timeout=10s --start-period=30s --retries=3 \
    CMD curl -f http://localhost:8080/health || exit 1

# Default command
ENTRYPOINT ["/app/llama-server"]
CMD ["--host", "0.0.0.0", "--port", "8080"]
