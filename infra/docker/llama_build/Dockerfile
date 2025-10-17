# syntax=docker/dockerfile:1.6

FROM golang:1.25 AS llama-build
WORKDIR /src
ARG TARGETARCH
ARG LLAMA_CMAKE_ARGS
COPY third_party/llama.cpp /src/third_party/llama.cpp
# TEMPORARY: Cache mounts disabled to force clean rebuild (2025-10-17)
# RUN --mount=type=cache,id=llama-apt-cache,target=/var/cache/apt \
#     --mount=type=cache,id=llama-apt-lists,target=/var/lib/apt/lists \
#     --mount=type=cache,id=llama-build-tree,target=/opt/llama-build \
#     --mount=type=cache,id=llama-ccache,target=/opt/llama-ccache \
RUN set -eux; \
    export DEBIAN_FRONTEND=noninteractive; \
    apt-get update; \
    apt-get install -y --no-install-recommends \
    build-essential \
    cmake \
    libcurl4-openssl-dev \
    libvulkan-dev \
    glslc \
    ocl-icd-opencl-dev \
    pkg-config; \
    export CCACHE_DIR=/opt/llama-ccache; \
    arch="${TARGETARCH:-$(uname -m)}"; \
    build_root="/opt/llama-build/${arch}"; \
    rm -f "${build_root}/CMakeCache.txt"; \
    rm -rf "${build_root}/CMakeFiles"; \
    if [ "$arch" = "arm64" ] || [ "$arch" = "aarch64" ]; then \
    # Keep instruction set generic to maximize compatibility and let ggml
    # pick features. GGML_CPU_ARM_ARCH handles baseline selection.
    baseline="${LLAMA_ARM_BASELINE:-armv8-a}"; \
    else \
    baseline=""; \
    fi; \
    # TEMPORARY FIX (2025-10-17): Force CPU-only build due to Vulkan corruption bug on ARM64 Adreno
    # TODO: Re-enable Vulkan once upstream fixes verified (test with llama.cpp b6800+)
    # Original: -DGGML_VULKAN=ON -DGGML_OPENCL=ON
    default_cmake_args='-DLLAMA_BUILD_EXAMPLES=OFF -DLLAMA_BUILD_TOOLS=OFF -DLLAMA_BUILD_SERVER=OFF -DGGML_LTO=OFF -DGGML_VULKAN=OFF -DGGML_OPENCL=OFF'; \
    cmake_args="${LLAMA_CMAKE_ARGS:-$default_cmake_args}"; \
    if [ -n "$baseline" ]; then \
    case " $cmake_args " in \
    *' -DGGML_CPU_ARM_ARCH='*) ;; \
    *) cmake_args="$cmake_args -DGGML_CPU_ARM_ARCH=${baseline}" ;; \
    esac; \
    fi; \
    cmake -DLLAMA_NATIVE=OFF $cmake_args \
    -S /src/third_party/llama.cpp \
    -B "${build_root}" \
    -DLLAMA_BUILD_TESTS=OFF \
    -DBUILD_SHARED_LIBS=OFF \
    -DLLAMA_BUILD_COMMON=ON \
    -DLLAMA_CURL=ON \
    -DGGML_CCACHE=ON; \
    cmake --build "${build_root}" --config Release; \
    mkdir -p /src/build; \
    for lib in libllama libggml libggml-base libggml-cpu libggml-vulkan libggml-opencl; do \
    src_path=$(find "${build_root}" -name "${lib}.a" -print | head -n1); \
    if [ -z "${src_path}" ]; then \
    echo "⚠️  Warning: ${lib}.a not found (Vulkan/OpenCL may be disabled)" >&2; \
    continue; \
    fi; \
    cp "${src_path}" "/src/build/${lib}.a"; \
    done
