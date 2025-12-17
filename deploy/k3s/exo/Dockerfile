ARG EXO_REF=5f18faec1758ffa79d6db1d463b4b8bca211a0a8
ARG BASE_IMAGE_AMD64=python:3.12-slim-bookworm
ARG BASE_IMAGE_ARM64=python:3.11-slim-bookworm

FROM ${BASE_IMAGE_AMD64} AS base-amd64
FROM ${BASE_IMAGE_ARM64} AS base-arm64

ARG TARGETARCH
FROM base-${TARGETARCH}

ARG EXO_REF
ARG LLVMLITE_VERSION_AMD64=0.45.0
ARG LLVMLITE_VERSION_ARM64=0.43.0

ENV PIP_DISABLE_PIP_VERSION_CHECK=1 \
    PYTHONDONTWRITEBYTECODE=1 \
    PYTHONUNBUFFERED=1

RUN apt-get update && apt-get install -y --no-install-recommends \
    ca-certificates \
    clang \
    git \
    libgl1 \
    libglib2.0-0 \
  && rm -rf /var/lib/apt/lists/*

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
  && python -m pip install --no-cache-dir -e .

COPY deploy/k3s/exo/patches /opt/exo/patches
RUN python /opt/exo/patches/apply_patches.py

USER exo
CMD ["python", "-m", "exo.main"]
