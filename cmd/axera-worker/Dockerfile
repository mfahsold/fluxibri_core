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
FROM debian:12-slim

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
        && rm -rf /var/lib/apt/lists/*

# Verify requests is installed and install via pip if missing (redundancy)
RUN python3 -c "import requests" || (apt-get update && apt-get install -y python3-pip && pip3 install requests --break-system-packages)

WORKDIR /opt/axera-worker

# Copy artifacts
COPY --from=builder /out/axera-worker ./axera-worker
COPY --from=builder /out/npu_process.py ./npu_process.py

# Ensure script is executable and prepare model mount directory
RUN chmod 755 ./npu_process.py && mkdir -p /models/axera && \
    printf '#!/bin/sh\n# Stub to satisfy KubeAI startup probe\nif [ "$1" = "cp" ] || [ "$1" = "run" ]; then exit 0; fi\nexit 0\n' > /usr/bin/ollama && \
    chmod +x /usr/bin/ollama && \
    ln -sf /usr/bin/ollama /bin/ollama 2>/dev/null || true && \
    mkdir -p /opt/axera-mock && \
    printf '#!/bin/sh\necho "[Mock Axera Runtime] No real NPU hardware detected"\necho "This is a stub binary for testing without real Axera hardware"\nsleep infinity\n' > /opt/axera-mock/main_axcl_aarch64 && \
    chmod +x /opt/axera-mock/main_axcl_aarch64

EXPOSE 9002

ENTRYPOINT ["./axera-worker"]
