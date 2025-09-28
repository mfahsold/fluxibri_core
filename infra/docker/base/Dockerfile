FROM python:3.13-slim
ARG TARGETPLATFORM
WORKDIR /app
RUN apt-get update && \
    # ffmpeg is required for the Memvid tests
    apt-get install -y --no-install-recommends ffmpeg && \
    apt-get install -y --no-install-recommends \
    build-essential cmake git swig libopenblas-dev liblapack-dev ccache && \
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
    cd / && rm -rf /tmp/faiss; \
    fi && \
    rm -rf /var/lib/apt/lists/*
ENV FORCE_CMAKE=1 \
    GGML_CCACHE=ON \
    PIP_DEFAULT_TIMEOUT=2400 \
    PIP_RETRIES=30

RUN if [ "$TARGETPLATFORM" = "linux/arm64" ]; then \
      arm_baseline="${LLAMA_ARM_BASELINE:-armv8-a}"; \
      export CMAKE_ARGS="-DLLAMA_NATIVE=OFF -DLLAMA_ARM_NEON=ON -DLLAMA_ARM_DOTPROD=OFF -DLLAMA_I8MM=OFF -DGGML_CPU_ARM_ARCH=${arm_baseline}"; \
      export CFLAGS="-march=${arm_baseline}"; \
      export CXXFLAGS="$CFLAGS"; \
    else \
      export CMAKE_ARGS="-DLLAMA_NATIVE=OFF"; \
    fi
