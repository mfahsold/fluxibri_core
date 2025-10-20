FROM python:3.13-slim

# Docker automatically sets TARGETPLATFORM when building with --platform
# Must declare ARG to receive it: https://docs.docker.com/engine/reference/builder/#automatic-platform-args-in-the-global-scope
ARG TARGETPLATFORM

WORKDIR /app
RUN apt-get update && \
    # ffmpeg is required for the Memvid tests
    apt-get install -y --no-install-recommends ffmpeg curl && \
    apt-get install -y --no-install-recommends \
    build-essential cmake git swig libopenblas-dev liblapack-dev ccache && \
    # Vulkan support for GPU acceleration (ARM64 Adreno, AMD64 integrated/discrete)
    apt-get install -y --no-install-recommends \
    libvulkan1 mesa-vulkan-drivers vulkan-tools && \
    # ONNX Runtime for embed_server (semantic embeddings for RAG)
    # Enables both amd64 (libonnxruntime1 package) and arm64 (compiled from source)
    if [ "$TARGETPLATFORM" = "linux/amd64" ]; then \
      apt-get install -y --no-install-recommends libonnxruntime1 libonnxruntime-dev; \
    elif [ "$TARGETPLATFORM" = "linux/arm64" ]; then \
      apt-get install -y --no-install-recommends git wget && \
      cd /tmp && \
      wget -q https://github.com/microsoft/onnxruntime/releases/download/v1.22.0/onnxruntime-linux-aarch64-1.22.0.tgz && \
      tar xzf onnxruntime-linux-aarch64-1.22.0.tgz && \
      cp onnxruntime-linux-aarch64-1.22.0/lib/*.so* /usr/local/lib/ && \
      mkdir -p /usr/local/include/onnxruntime && \
      cp -r onnxruntime-linux-aarch64-1.22.0/include/* /usr/local/include/onnxruntime/ && \
      ldconfig && \
      rm -rf onnxruntime-* /tmp/onnx* && \
      ldconfig; \
    fi && \
    if [ "$TARGETPLATFORM" = "linux/amd64" ]; then \
    apt-get install -y --no-install-recommends libfaiss-dev && \
    ln -s /usr/include/faiss /usr/local/include/faiss; \
    elif [ "$TARGETPLATFORM" = "linux/arm64" ]; then \
    apt-get install -y --no-install-recommends python3-dev python3-numpy libgflags-dev && \
    git clone --depth 1 https://github.com/facebookresearch/faiss.git /tmp/faiss && \
    cd /tmp/faiss && \
    cmake -B build -DFAISS_ENABLE_GPU=OFF -DFAISS_ENABLE_PYTHON=ON -DPython_EXECUTABLE=/usr/bin/python3 . && \
    make -C build -j$(nproc) && \
    make -C build install && \
    ln -s /usr/local/include/faiss /usr/include/faiss && \
    cd / && rm -rf /tmp/faiss; \
    fi && \
    rm -rf /var/lib/apt/lists/*

ENV FORCE_CMAKE=1 \
    GGML_CCACHE=ON \
    PIP_DEFAULT_TIMEOUT=2400 \
    PIP_RETRIES=30

RUN if [ "$TARGETPLATFORM" = "linux/arm64" ]; then \
      arm_baseline="${LLAMA_ARM_BASELINE:-armv8-a}"; \
      export CMAKE_ARGS="-DLLAMA_NATIVE=OFF -DLLAMA_ARM_NEON=ON -DGGML_CPU_ARM_ARCH=${arm_baseline} -DGGML_LTO=OFF"; \
    else \
      export CMAKE_ARGS="-DLLAMA_NATIVE=OFF"; \
    fi
