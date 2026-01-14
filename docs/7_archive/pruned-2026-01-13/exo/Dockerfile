ARG EXO_REF=5f18faec1758ffa79d6db1d463b4b8bca211a0a8
ARG ROCM_VERSION=6.0
ARG BASE_IMAGE_AMD64=python:3.12-slim-bookworm
ARG BASE_IMAGE_ARM64=python:3.11-slim-bookworm

FROM ${BASE_IMAGE_AMD64} AS base-amd64
FROM ${BASE_IMAGE_ARM64} AS base-arm64

ARG TARGETARCH
FROM base-${TARGETARCH}

# Re-declare ARGs after FROM for this stage
ARG TARGETARCH
ARG EXO_REF=5f18faec1758ffa79d6db1d463b4b8bca211a0a8
ARG ROCM_VERSION=6.0
ARG LLVMLITE_VERSION_AMD64=0.45.0
ARG LLVMLITE_VERSION_ARM64=0.43.0
ARG TORCH_VERSION=2.3.1
ARG TORCH_INDEX_URL=https://download.pytorch.org/whl/cpu

ENV PIP_DISABLE_PIP_VERSION_CHECK=1 \
    PYTHONDONTWRITEBYTECODE=1 \
    PYTHONUNBUFFERED=1

RUN apt-get update && apt-get install -y --no-install-recommends \
    build-essential \
    ca-certificates \
    clang \
    curl \
    gnupg \
    git \
    libdrm-dev \
    libgl1 \
    libglib2.0-0 \
    libopenblas-dev \
    libomp-dev \
    ocl-icd-opencl-dev \
    opencl-headers \
    clinfo \
    pkg-config \
    python3-dev \
  && rm -rf /var/lib/apt/lists/*

# ROCm OpenCL runtime (amd64 only) so tinygrad's GPU/OpenCL backend can prefer the AMD GPU.
RUN if [ "${TARGETARCH}" = "amd64" ]; then \
      echo "deb [arch=amd64] https://repo.radeon.com/rocm/apt/${ROCM_VERSION}/ ubuntu main" > /etc/apt/sources.list.d/rocm.list && \
      curl -fsSL https://repo.radeon.com/rocm/rocm.gpg.key | gpg --dearmor -o /etc/apt/trusted.gpg.d/rocm.gpg && \
      apt-get update && \
      apt-get install -y --no-install-recommends rocm-opencl-runtime rocminfo hip-runtime-amd || echo "ROCM installation failed, continuing..." && \
      rm -rf /var/lib/apt/lists/*; \
    fi

RUN mkdir -p /etc/OpenCL/vendors && \
    echo "libnvidia-opencl.so.1" > /etc/OpenCL/vendors/nvidia.icd

RUN useradd --create-home --uid 1000 exo
WORKDIR /opt/exo

RUN git clone https://github.com/exo-explore/exo.git . \
  && git checkout "${EXO_REF}" \
  && rm -rf .git

RUN python -m pip install --no-cache-dir --upgrade pip \
  && case "${TARGETARCH}" in \
      amd64) llvmlite_ver="${LLVMLITE_VERSION_AMD64}" ;; \
      arm64) llvmlite_ver="${LLVMLITE_VERSION_ARM64}" ;; \
      *) echo "Unsupported arch: ${TARGETARCH}" >&2; exit 1 ;; \
    esac \
  && python -m pip install --no-cache-dir "llvmlite==${llvmlite_ver}" \
  && python -m pip install --no-cache-dir "torch==${TORCH_VERSION}" --extra-index-url "${TORCH_INDEX_URL}" \
  && python -m pip install --no-cache-dir -e .

COPY patches /opt/exo/patches
RUN python /opt/exo/patches/apply_patches.py

USER exo
ENV ROCM_PATH=/opt/rocm \
    LD_LIBRARY_PATH=/opt/rocm/lib:/opt/rocm/lib64:/usr/local/cuda/lib64:/usr/lib/aarch64-linux-gnu/tegra
CMD ["python", "-m", "exo.main"]
