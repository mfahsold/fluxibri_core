# Exo with Tinygrad 0.12.0 - RDNA3 Support + Rust Bindings
# =============================================================================
# This Dockerfile builds Exo with:
#   - Tinygrad 0.12.0+ for AMD RDNA3 support via AM backend
#   - Rust nightly for exo_pyo3_bindings compilation
#   - Python 3.13+ (required by Exo's pyproject.toml)
#   - CPU-only PyTorch to keep image small (~600MB vs 2.5GB)
#   - uv for workspace-aware package building
#
# Build:
#   docker buildx build --builder cluster-builder --platform linux/amd64,linux/arm64 \
#     -t <CONTROL_PLANE_IP>:30500/exo:tinygrad-0.12 --push .
#
# Root causes fixed:
#   - Python 3.11 -> 3.13+ (Exo requires 3.13 for PEP 695 + async improvements)
#   - CUDA PyTorch -> CPU-only PyTorch (saves 2GB)
#   - Added Rust nightly + uv for proper workspace build with exo_pyo3_bindings
# =============================================================================

FROM python:3.13-slim AS base

# Install build dependencies in batches to reduce peak memory usage
# (ARM64 OOM fix: LLVM/Clang decompression can use 20GB+ RAM on low-memory systems)
RUN apt-get update && apt-get install -y --no-install-recommends \
    git \
    ca-certificates \
    curl \
    build-essential \
    pkg-config \
    tini \
    && rm -rf /var/lib/apt/lists/*

# Install LLVM/Clang separately (large packages that expand significantly during install)
RUN apt-get update && apt-get install -y --no-install-recommends \
    clang \
    llvm \
    && rm -rf /var/lib/apt/lists/*

# Install OpenCL for AMD GPUs
RUN apt-get update && apt-get install -y --no-install-recommends \
    ocl-icd-libopencl1 \
    opencl-headers \
    clinfo \
    && rm -rf /var/lib/apt/lists/*

# Install Rust (nightly required for exo_pyo3_bindings)
ENV RUSTUP_HOME=/usr/local/rustup
ENV CARGO_HOME=/usr/local/cargo
ENV PATH=/usr/local/cargo/bin:$PATH
RUN curl --proto '=https' --tlsv1.2 -sSf https://sh.rustup.rs | sh -s -- -y --default-toolchain nightly && \
    rustup target add x86_64-unknown-linux-gnu aarch64-unknown-linux-gnu 2>/dev/null || true && \
    echo "Rust version: $(rustc --version)"

# Install uv (modern Python package manager)
RUN pip install --no-cache-dir uv

WORKDIR /app

# Clone exo (latest main branch)
RUN git clone --depth=1 https://github.com/exo-explore/exo.git . && \
    echo "Exo commit: $(git rev-parse --short HEAD)"

# Upgrade pip and install maturin for Rust bindings
RUN pip install --no-cache-dir --upgrade pip maturin

# Install tinygrad 0.12.0+ FIRST (for RDNA3 AM backend support)
RUN pip install --no-cache-dir "tinygrad>=0.12.0"

# Verify tinygrad version
RUN python -c "import tinygrad; print(f'Tinygrad version installed: {getattr(tinygrad, \"__version__\", \"unknown\")}')"

# Install PyTorch CPU-only FIRST to avoid pulling in CUDA libraries (~2GB)
RUN pip install --no-cache-dir \
    torch --index-url https://download.pytorch.org/whl/cpu

# Install remaining dependencies
RUN pip install --no-cache-dir \
    aiohttp>=3.9.0 \
    aiofiles \
    types-aiofiles \
    tqdm>=4.66.0 \
    pillow>=10.0.0 \
    numpy>=1.26.0 \
    jinja2>=3.1.0 \
    requests>=2.31.0 \
    pydantic>=2.0.0 \
    pydantic-settings>=2.0.0 \
    colorama>=0.4.6 \
    safetensors>=0.4.0 \
    greenlet>=3.0.0 \
    huggingface-hub>=0.20.0 \
    psutil>=5.9.0 \
    loguru>=0.7.0 \
    textual>=0.40.0 \
    anyio==4.11.0 \
    bidict>=0.23.0 \
    transformers>=4.35.0 \
    accelerate>=0.25.0 \
    fastapi>=0.109.0 \
    uvicorn>=0.25.0 \
    tiktoken>=0.5.0 \
    protobuf>=4.0.0 \
    grpcio>=1.60.0 \
    cryptography>=41.0.0 \
    rustworkx>=0.17.0 \
    hypercorn>=0.18.0 \
    httpx>=0.28.0 \
    openai-harmony>=0.0.8 \
    filelock>=3.18.0

# Build and install Exo with Rust bindings using uv (workspace-aware)
# Step 1: Build the exo_pyo3_bindings wheel from the workspace
RUN cd /app/rust/exo_pyo3_bindings && \
    echo "Building exo_pyo3_bindings with maturin..." && \
    maturin build --release --out /app/dist/ && \
    pip install --no-cache-dir /app/dist/exo_pyo3_bindings*.whl && \
    echo "Rust bindings built and installed successfully"

# Step 2: Install Exo package (use pip with --no-deps to avoid re-pulling pyproject.toml deps)
# We already installed most deps manually above
RUN cd /app && pip install --no-cache-dir --no-deps -e . 2>&1 || \
    echo "Note: Exo editable install failed, using PYTHONPATH fallback"

# Verify exo_pyo3_bindings installed
RUN python -c "from exo_pyo3_bindings import ConnectionUpdate; print('Rust bindings OK')" || \
    (echo "ERROR: Rust bindings not available - this is required for Exo to function" && exit 1)

# Patch multiprocessing context bug (spawn method safety)
RUN python - <<'PY'
from pathlib import Path
import glob

# Find main.py
for path in glob.glob("/app/**/main.py", recursive=True):
    path = Path(path)
    data = path.read_text()
    needle = 'mp.set_start_method("spawn")'
    if needle in data:
        replacement = '''if mp.get_start_method(allow_none=True) != "spawn":
        try:
            mp.set_start_method("spawn")
        except RuntimeError:
            pass  # Context already set'''
        path.write_text(data.replace(needle, replacement))
        print(f"Patched multiprocessing in {path}")
        break
PY

# Patch anyio import bug - EXO upstream incorrectly uses __MemoryObjectStreamState (double underscore)
# but anyio 4.11.0 exports MemoryObjectStreamState (no underscore prefix) - revert to the correct name
RUN python - <<'PY'
from pathlib import Path
import glob

# Find channels.py and fix the anyio import
for path in glob.glob("/app/**/channels.py", recursive=True):
    path = Path(path)
    data = path.read_text()

    # Fix EXO upstream's incorrect double-underscore to no underscore
    if "__MemoryObjectStreamState" in data:
        fixed = data.replace("__MemoryObjectStreamState", "MemoryObjectStreamState")
        path.write_text(fixed)
        print(f"Patched __MemoryObjectStreamState -> MemoryObjectStreamState in {path}")
        break
    # Also fix single underscore variant if present
    elif "_MemoryObjectStreamState" in data and "__MemoryObjectStreamState" not in data:
        fixed = data.replace("_MemoryObjectStreamState", "MemoryObjectStreamState")
        path.write_text(fixed)
        print(f"Patched _MemoryObjectStreamState -> MemoryObjectStreamState in {path}")
        break
PY

# Patch resource limit bug - EXO tries to set FD limit to 65535 which fails in containers
# when hard limit is lower. Use min() to respect container limits.
RUN python - <<'PY'
from pathlib import Path
import glob

# Find main.py and fix the resource limit
for path in glob.glob("/app/**/main.py", recursive=True):
    path = Path(path)
    data = path.read_text()

    # Look for the problematic line
    needle = "resource.setrlimit(resource.RLIMIT_NOFILE, (max(soft, 65535), hard))"
    if needle in data:
        # Replace with safe version that respects hard limits
        replacement = "resource.setrlimit(resource.RLIMIT_NOFILE, (min(max(soft, 65535), hard), hard))"
        path.write_text(data.replace(needle, replacement))
        print(f"Patched resource limit in {path}")
        break
PY

# Environment configuration
ENV PYTHONUNBUFFERED=1
ENV PYTHONPATH=/app/src:/app
ENV LOGURU_LEVEL=INFO
ENV HF_HOME=/models/huggingface
ENV EXO_HOME=/models/exo
ENV TMPDIR=/models/exo/tmp

# GPU detection environment (let tinygrad auto-detect)
# For AMD RDNA3: Set AMD=1 to use native AM backend
# For OpenCL fallback: unset AMD (default)
ENV HSA_OVERRIDE_GFX_VERSION=11.0.0
ENV TINYGRAD_DEBUG=1

EXPOSE 52415 50051 5678

HEALTHCHECK --interval=30s --timeout=10s --start-period=120s --retries=3 \
    CMD python -c "import sys; sys.path.insert(0, '/app/src'); from exo.inference.tinygrad.inference import TinygradDynamicShardInferenceEngine; print('OK')" || exit 1

# Use tini as init process to properly handle signals and zombie reaping
# This is critical for running Python/Rust async processes in containers
ENTRYPOINT ["/usr/bin/tini", "--"]

# NOTE: We use python -c with explicit sys.argv instead of python -m exo.main
# because containerd doesn't properly pass args when using -m module invocation.
# This workaround sets sys.argv before calling main() which works in both Docker and containerd.
CMD ["python3", "-u", "-c", "import sys; sys.path.insert(0, '/app/src'); from exo.main import main; sys.argv = ['exo.main', '--no-api', '-v']; main()"]
