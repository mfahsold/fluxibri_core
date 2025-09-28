# syntax=docker/dockerfile:1.6

FROM golang:1.25 AS llama-build
WORKDIR /src
ARG TARGETARCH
ARG LLAMA_CMAKE_ARGS
COPY third_party/llama.cpp /src/third_party/llama.cpp
RUN --mount=type=cache,id=llama-apt-cache,target=/var/cache/apt \
    --mount=type=cache,id=llama-apt-lists,target=/var/lib/apt/lists \
    --mount=type=cache,id=llama-build-tree,target=/opt/llama-build \
    --mount=type=cache,id=llama-ccache,target=/opt/llama-ccache \
    set -eux; \
    export DEBIAN_FRONTEND=noninteractive; \
    apt-get update; \
    apt-get install -y --no-install-recommends \
        build-essential \
        cmake \
        libcurl4-openssl-dev \
        pkg-config; \
    export CCACHE_DIR=/opt/llama-ccache; \
    build_root="/opt/llama-build/${TARGETARCH:-$(uname -m)}"; \
    if [ "${TARGETARCH}" = "arm64" ]; then \
        # Keep instruction set generic to maximize compatibility; feature
        # toggles are handled via CMake (LLAMA_ARM_DOTPROD/I8MM) already.
        export CFLAGS="-march=armv8-a"; \
        export CXXFLAGS="$CFLAGS"; \
    fi; \
    cmake -DLLAMA_NATIVE=OFF ${LLAMA_CMAKE_ARGS:--DLLAMA_ARM_DOTPROD=OFF -DLLAMA_I8MM=OFF -DLLAMA_BUILD_EXAMPLES=OFF -DLLAMA_BUILD_TOOLS=OFF -DLLAMA_BUILD_SERVER=OFF} \
        -S /src/third_party/llama.cpp \
        -B "${build_root}" \
        -DLLAMA_BUILD_TESTS=OFF \
        -DBUILD_SHARED_LIBS=OFF \
        -DLLAMA_BUILD_COMMON=ON \
        -DLLAMA_CURL=ON \
        -DGGML_CCACHE=ON; \
    cmake --build "${build_root}" --config Release; \
    mkdir -p /src/build; \
    sh -c 'lib=$(find "'"${build_root}"'" -name "libllama.*" | head -n1); cp "$lib" /src/build/'
