FROM python:3.11-slim
ARG TARGETPLATFORM
WORKDIR /app
RUN apt-get update && \
    apt-get install -y --no-install-recommends \
    build-essential cmake git swig libopenblas-dev liblapack-dev && \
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
ENV POETRY_VERSION=2.1.3 \
    POETRY_VIRTUALENVS_CREATE=false \
    PIP_DISABLE_PIP_VERSION_CHECK=1 \
    FORCE_CMAKE=1 \
    GGML_CCACHE=OFF \
    # Larger packages like the CUDA toolchain can stall downloads. Give pip more time
    # and retries to avoid intermittent timeouts during image builds.
    PIP_DEFAULT_TIMEOUT=2400 \
    PIP_RETRIES=30 \
    POETRY_HTTP_TIMEOUT=600

RUN if [ "$TARGETPLATFORM" = "linux/arm64" ]; then \
      export CMAKE_ARGS="-DLLAMA_NATIVE=OFF -DLLAMA_ARM_NEON=ON -DLLAMA_ARM_DOTPROD=OFF -DLLAMA_I8MM=OFF" && \
      export CFLAGS="-march=armv8-a" && \
      export CXXFLAGS="-march=armv8-a"; \
    else \
      export CMAKE_ARGS="-DLLAMA_NATIVE=OFF"; \
    fi && \
    export LLAMA_CMAKE_ARGS="$CMAKE_ARGS" && \
    pip install --no-cache-dir poetry==$POETRY_VERSION
COPY pyproject.toml poetry.lock ./
RUN pip install --no-cache-dir faiss-cpu==1.7.4 || true
RUN poetry install --only main --no-root --no-interaction && \
    pip check && \
    python -OO -m compileall -q .
RUN pip install --no-cache-dir grpcio-tools
RUN if [ "$TARGETPLATFORM" = "linux/arm64" ]; then \
        export CMAKE_ARGS="-DLLAMA_NATIVE=OFF -DLLAMA_ARM_NEON=ON -DLLAMA_ARM_DOTPROD=OFF -DLLAMA_I8MM=OFF" && \
        export CFLAGS="-march=armv8-a" && \
        export CXXFLAGS="-march=armv8-a"; \
    else \
        export CMAKE_ARGS="-DLLAMA_NATIVE=OFF"; \
    fi && \
    export LLAMA_CMAKE_ARGS="$CMAKE_ARGS" && \
    poetry install --only main --no-root --no-interaction && \
    pip check && \
    python -OO -m compileall -q .
RUN pip install --no-cache-dir grpcio-tools
