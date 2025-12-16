# ============================================================
# Builder image
# ============================================================
FROM golang:1.24-bullseye AS builder

WORKDIR /src

# Download dependencies
COPY go.mod go.sum ./
RUN go mod download

# Copy the entire repository
COPY . .

# Respect buildx-provided target platform (defaults to linux/amd64)
ARG TARGETOS
ARG TARGETARCH
RUN CGO_ENABLED=0 GOOS=${TARGETOS:-linux} GOARCH=${TARGETARCH:-amd64} \
    go build -trimpath -ldflags="-s -w" -o /out/axera-worker ./cmd/axera-worker

# Ship the Python helper alongside the binary
RUN install -m 755 cmd/axera-worker/npu_process.py /out/npu_process.py

# ============================================================
# Runtime image
# ============================================================
FROM ubuntu:24.04

ENV PYTHONUNBUFFERED=1 \
    PIP_NO_CACHE_DIR=1 \
    PIP_BREAK_SYSTEM_PACKAGES=1

RUN apt-get update && \
        apt-get install -y --no-install-recommends \
            python3 \
            python3-pip \
            python3-venv \
            python3-requests \
            ca-certificates \
            libgomp1 \
            wget \
            curl \
            g++ \
            nscd \
        && rm -rf /var/lib/apt/lists/*

# Install python dependencies
RUN pip3 install --break-system-packages requests regex "tokenizers>=0.22.0,<=0.23.0" transformers jinja2

WORKDIR /opt/axera-worker

# Copy artifacts
COPY --from=builder /out/axera-worker ./axera-worker
COPY --from=builder /out/npu_process.py ./npu_process.py
COPY cmd/axera-worker/c_shim/shim.c ./shim.c

# Compile shim
RUN gcc -fPIC -shared -o libshim.so shim.c -ldl

# Create startup script
RUN printf '#!/bin/sh\nmkdir -p /var/run/nscd\n/usr/sbin/nscd\nexport LD_PRELOAD=/opt/axera-worker/libshim.so\nexec ./axera-worker "$@"\n' > /opt/axera-worker/entrypoint.sh && \
    chmod +x /opt/axera-worker/entrypoint.sh

# Ensure script is executable and prepare model mount directory
RUN chmod 755 ./npu_process.py && mkdir -p /models/axera && \
    printf '#!/bin/sh\n# Stub to satisfy KubeAI startup probe\nif [ "$1" = "cp" ] || [ "$1" = "run" ]; then exit 0; fi\nexit 0\n' > /usr/bin/ollama && \
    chmod +x /usr/bin/ollama && \
    ln -sf /usr/bin/ollama /bin/ollama 2>/dev/null || true && \
    mkdir -p /opt/axera-mock && \
    printf '#!/bin/sh\necho "[Mock Axera Runtime] No real NPU hardware detected"\necho "This is a stub binary for testing without real Axera hardware"\nsleep infinity\n' > /opt/axera-mock/main_axcl_aarch64 && \
    chmod +x /opt/axera-mock/main_axcl_aarch64

EXPOSE 9002

ENTRYPOINT ["/opt/axera-worker/entrypoint.sh"]
