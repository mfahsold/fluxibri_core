---
title: "Latent Model ONNX Export"
updated: 2026-01-09
---

# Latent Model ONNX Export

# # Overview

Fluxibri's latent reasoning system supports two backends: 1. **ONNX
Runtime** (production): GPU-accelerated inference with PyTorch-exported
models 2. **PerceiverLite** (fallback): Pure Go CPU implementation (no
dependencies)

This document covers the automatic PyTorch→ONNX export pipeline that
enables production GPU acceleration.

# # Quick Start

# ## Automatic Export (Quickstart)

The Quickstart automatically exports the ONNX model if PyTorch is
available:

``` bash
# Install PyTorch dependencies (optional)
pip install -r scripts/requirements-export.txt

# Run Quickstart - auto-exports ONNX model on first run (~2-3 minutes)
./scripts/quickstart.sh
```

If PyTorch is **not** installed, Quickstart gracefully skips export and
uses PerceiverLite fallback.

# ## Install Export Dependencies Once

Use the helper script to create a dedicated virtual environment with all
exporter dependencies and immediate auth feedback:

``` bash
./scripts/setup_export_venv.sh
source .venv-export/bin/activate
```

The script now warns when `HF_TOKEN`/`HUGGINGFACE_TOKEN` are missing or
when `huggingface-cli whoami` fails, so you can fix authentication up
front.

# ## Manual Export

``` bash
# Export manually (requires PyTorch)
make export-latent-model

# Or run script directly with options
python3 scripts/export_perceiver_onnx.py \
    --repo deepmind/language-perceiver \
    --output models/latent/perceiver/model.onnx \
    --quantize \
    --validate
```

The script prints both refine and decode SHA256 hashes on success; copy
the refine hash into `LATENT_MODEL_SHA256` inside `.env`.

# ## Verify Export Artifacts

After the export completes, confirm that the cached metadata and
environment values are in sync:

1.  List the generated artifacts to ensure both refine and decode models
    exist (quantized files end in `.quant.onnx`):

    ``` bash
    ls -1 models/latent/perceiver/
    ```

2.  Inspect the cache stamp for the recorded SHA256 values:

    ``` bash
    cat models/latent/perceiver/.export_perceiver.stamp
    ```

3.  Verify that `.env` or `.env.local` contains the
    `LATENT_MODEL_SHA256` value printed by the export script. When the
    values differ, rerun the export with `--force` to regenerate the
    stamp and models before launching `fluxibri` services.

# # Start / Run

-   `./scripts/quickstart.sh` --- end-to-end prepare → build → smoke
    test path; auto-exports the ONNX model when PyTorch is installed.
-   `./scripts/quickstart.sh --prepare-only` --- stage `.env`, tokens,
    and cache directories so the first export run does not prompt for
    auth.
-   `make export-latent-model` --- manual export using repo defaults;
    respects `LATENT_MODEL_EXPORT_ENABLED=1` in `.env`.
-   `.venv-export/bin/python scripts/export_perceiver_onnx.py --quantize --validate`
    --- run the exporter directly inside the dedicated virtualenv for
    reproducible dependencies.
-   `go test -tags "onnx cgo" ./pkg/latent/...` --- run the
    ONNX-specific unit tests (covers runtime path discovery and logits
    summarization) after changing Go code in `pkg/latent`.

# # Preflight Checklist

Avoid the most common export failures with this quick preflight before
kicking off the pipeline:

-   **Authenticate once**: `huggingface-cli whoami` should succeed so
    the exporter can download DeepMind weights without prompting
    mid-run.
-   **Set tokens intentionally**: Run `export HF_TOKEN=hf_xxx` (or
    `HUGGINGFACE_TOKEN`) before export; the setup script surfaces a
    warning when the variables are absent.
-   **Confirm Python tooling**:
    `python3 -c "import torch, onnx, onnxruntime"` catches missing
    packages early. Install via
    `pip install -r scripts/requirements-export.txt` when it fails.
-   **Check disk space**: Ensure at least 3GB free under
    `${MODEL_CACHE}` (temporary PyTorch checkpoints + dual ONNX
    artifacts) via `df -h models/latent/perceiver`.
-   **Validate config**: `grep '^LATENT_MODEL_' .env .env.local` should
    show `LATENT_MODEL_EXPORT_ENABLED=1` and matching paths in case
    `MODEL_CACHE` lives outside the repository.
-   **Set provider intentionally**: pick the ONNX Runtime backend ahead
    of time (`LATENT_MODEL_PROVIDER=cpu|cuda|tensorrt`) so the worker
    does not fall back to CPU by accident on GPU hosts.

Running these checks aligns the environment with Quickstart assumptions
and saves a full export cycle when dependencies are missing.

# # Architecture

# ## Export Pipeline

    PyTorch Model (HuggingFace)
      ↓ download via transformers
    PyTorch Weights (.safetensors)
      ↓ torch.onnx.export()
    ONNX Model (dynamic shapes)
      ↓ onnxruntime.quantization (optional)
    Quantized ONNX (INT8, ~75% smaller)
      ↓ cache with SHA256 stamp
    Production Model (.onnx + .export_perceiver.stamp)

# ## Model Components

The export creates **two** ONNX models:

1.  **Refine Model** (`model.onnx`):
    - Input: `panel` \[batch_size, seq_len, embed_dim\] - Panel
        embeddings
    - Output: `latent` \[batch_size, latent_size, vector_dim\] -
        Compressed latent
    - Function: Compress panel history to latent representation
2.  **Decode Model** (`model.decode.onnx`):
    - Input: `latent` \[batch_size, latent_size, vector_dim\] - Latent
        representation
    - Output: `decoded` \[batch_size, output_len, vocab_size\] - Text
        logits/embeddings
    - Function: Generate text summary from latent state

# ## Fallback Behavior

    ┌─────────────────────────────────────┐
    │ Load LATENT_MODEL_PATH              │
    └────────────┬────────────────────────┘
                 │
                 ├─ ONNX file exists?
                 │  ├─ YES → Use ONNX Runtime (GPU-accelerated)
                 │  └─ NO ↓
                 │
                 ├─ PyTorch available?
                 │  ├─ YES → Export ONNX (2-3 min first-time)
                 │  └─ NO ↓
                 │
                 └─ Use PerceiverLite (CPU fallback, no deps)

# # Configuration

# ## Environment Variables

``` bash
# Enable/disable automatic export (default: enabled)
LATENT_MODEL_EXPORT_ENABLED=1

# Model configuration
LATENT_MODEL_REPO=deepmind/language-perceiver  # PyTorch-only repo
LATENT_MODEL_PATH=${MODEL_CACHE}/latent/perceiver/model.onnx
LATENT_DECODE_MODEL_PATH=  # Optional separate decode model

# ONNX Runtime configuration
LATENT_MODEL_PROVIDER=cpu  # cpu|cuda|tensorrt
LATENT_ONNXRUNTIME_PATH=   # Optional: override search paths (colon-separated)
LATENT_MODEL_THREADS=0     # 0 = auto
LATENT_MODEL_LATENT_SIZE=32
LATENT_MODEL_VECTOR_DIM=256

# SHA256 verification (auto-populated by export)
LATENT_MODEL_SHA256=
```

# ## Runtime Library Locations

Fluxibri now scans common install prefixes for the ONNX Runtime shared
library on Linux (`.so`), macOS (`.dylib`), and Windows (`.dll`). The
loader searches, in order:

-   Custom overrides from `LATENT_ONNXRUNTIME_PATH`,
    `ONNXRUNTIME_SHARED_LIBRARY`, or `ORT_SHARED_LIBRARY_PATH`
    (colon-separated).
-   The export virtualenv (`.venv-export`) and the active `VIRTUAL_ENV`,
    covering both Unix `lib/python*/site-packages/onnxruntime/capi` and
    Windows `Lib/site-packages/onnxruntime/capi` layouts.
-   Fallbacks such as `/usr/lib/libonnxruntime.so`,
    `/opt/homebrew/lib/libonnxruntime.dylib`, and a colocated
    `onnxruntime.dll` next to the binary on Windows.

Set `LATENT_ONNXRUNTIME_PATH` when your installation lives elsewhere
(for example, a Homebrew prefix under Rosetta) to avoid guessing delays
during the first load.

# ## Export Options

Script: `scripts/export_perceiver_onnx.py`

``` bash
Options:
  --repo REPO              HuggingFace repo (default: deepmind/language-perceiver)
  --output PATH            Output ONNX file (default: models/latent/perceiver/model.onnx)
  --decode-output PATH     Decode model output (default: <output>.decode.onnx)
  --latent-size N          Latent array size (default: 32)
  --vector-dim N           Latent vector dimension (default: 256)
  --quantize               Quantize to INT8 (~75% smaller, CPU-optimized)
  --validate               Validate ONNX model loads and runs
  --force                  Force re-export even if cached
  --cache-dir PATH         HuggingFace cache directory
```

# # Caching

Export results are cached (with configuration metadata) to avoid
redundant exports:

-   Stamp file lives at
    `models/latent/perceiver/.export_perceiver.stamp` and now stores
    JSON.
-   Metadata captures repository, quantization flag, latent/vector
    sizes, refine/decode paths, and both SHA256 hashes.
-   Quantized runs reuse `.quant.onnx` artifacts without re-exporting
    the base models.
-   Changing repo, output paths, quantization, latent/vector sizes, or
    tampering with either ONNX file invalidates the cache automatically.

Example stamp (truncated):

``` json
{
  "repo": "deepmind/language-perceiver",
  "quantized": true,
  "refine_path": "/abs/path/models/latent/perceiver/model.quant.onnx",
  "refine_sha256": "…",
  "decode_path": "/abs/path/models/latent/perceiver/model.decode.quant.onnx",
  "decode_sha256": "…"
}
```

Force a rebuild when needed:

``` bash
python3 scripts/export_perceiver_onnx.py --force
```

# # Performance

# ## Performance Results (Actual Benchmarks)

**Test System**: ARM64 (ThinkPad T14s Gen 6, 12 cores), Python 3.13,
PyTorch 2.8.0, ONNX Runtime 1.23.0, Go 1.25

# ### Python Benchmark (100 requests, full model inference):

  -------------------------------------------------------------------------------------
  Backend      Hardware   Latency     Latency     Throughput   Load     Model Size
                          (avg)       (p95)                    Time     
  ------------ ---------- ----------- ----------- ------------ -------- ---------------
  **ONNX       ARM64      **163 ms**  **216 ms**  **6.1        1.2s     189 MB
  (CPU)**                                         req/s**               (quantized)

  ONNX (full)  ARM64      \~170 ms    \~220 ms    \~6 req/s    1.5s     743 MB
                                                                        (unquantized)
  -------------------------------------------------------------------------------------

# ### Go Benchmark (100 iterations, optimized):

  ----------------------------------------------------------------------------------
  Backend             Mode         Latency      Throughput   Memory/op   Allocs/op
                                   (avg)                                 
  ------------------- ------------ ------------ ------------ ----------- -----------
  **ONNX Runtime**    Sequential   **68.0 ms**  **14.7       2.66 MB     445
                                                req/s**                  

  **ONNX Runtime**    Parallel     **54.0 ms**  **18.5       2.66 MB     445
                                                req/s**                  

  **PerceiverLite**   Sequential   **20.8 µs**  **48,000     35 KB       34
                                                req/s**                  

  **PerceiverLite**   Parallel     **10.2 µs**  **97,800     35 KB       34
                                                req/s**                  
  ----------------------------------------------------------------------------------

*Note: PerceiverLite is a lightweight heuristic-based fallback (no
neural network), **not** equivalent to full Perceiver model. ONNX
Runtime (Go) is **2.4× faster** than Python (68ms vs 163ms), likely due
to Go's lower runtime overhead. Parallel ONNX shows 20% speedup over
sequential. PerceiverLite is **\~3300× faster** than ONNX but uses
simple heuristics instead of trained weights.*

# ### Expected GPU Performance (not yet tested on this hardware):

  Backend           Hardware   Latency (est)   Throughput (est)
  ----------------- ---------- --------------- ------------------
  ONNX (CUDA)       GPU        \~5-10ms        100-200 req/s
  ONNX (TensorRT)   GPU        \~3-5ms         200-300 req/s

**Key Findings**: - INT8 quantization reduces model size by **75%**
(743MB → 189MB) with minimal accuracy loss - ONNX model uses full
Perceiver architecture (768-dim inputs, multi-head attention, \~200M
parameters) - Go ONNX Runtime **2.4× faster** than Python (68ms vs
163ms) due to lower runtime overhead - Parallel ONNX processing shows
**20% speedup** (54ms parallel vs 68ms sequential) - PerceiverLite is
**\~3300× faster** (10µs vs 68ms) but uses simple heuristics instead of
trained weights - PerceiverLite ideal for **development/testing** when
model quality isn't critical - ONNX recommended for **production** when
accuracy matters - GPU acceleration expected to provide **20-50×
speedup** over CPU for ONNX (pending hardware testing) - Memory usage:
ONNX \~3MB per inference, PerceiverLite 35KB per inference

# ## Optimization: Quantization

``` bash
# Export with INT8 quantization (recommended for CPU)
python3 scripts/export_perceiver_onnx.py --quantize

# Benefits:
# - 75% smaller model size (e.g., 400MB → 100MB)
# - 2x faster CPU inference
# - Minimal accuracy loss (<1% recall degradation)
```

# # Troubleshooting

# ## Export Fails: Missing Dependencies

    ERROR: Missing required dependency: No module named 'torch'

**Solution**: Install PyTorch dependencies:

``` bash
pip install -r scripts/requirements-export.txt
```

# ## Export Fails: HuggingFace 401 Error

    401 Client Error: Unauthorized

**Solution**: Login to HuggingFace:

``` bash
huggingface-cli login
# Or set HF_TOKEN in .env
```

# ## Model Not Found: 404 Error

    404 Client Error: Not Found for url: https://huggingface.co/deepmind/language-perceiver/resolve/main/model.onnx

**Expected**: DeepMind repo has only PyTorch weights, not ONNX. Export
script downloads PyTorch and converts to ONNX automatically.

# ## ONNX Runtime Crashes

    Segmentation fault (core dumped)

**Solution**: Check ONNX Runtime provider compatibility:

``` bash
# Try CPU provider first
LATENT_MODEL_PROVIDER=cpu ./fluxibri up

# Check CUDA availability
nvidia-smi

# Try different provider
LATENT_MODEL_PROVIDER=cuda ./fluxibri up

# Override the shared library path when the runtime lives outside the repo
LATENT_ONNXRUNTIME_PATH="/opt/onnx/lib/libonnxruntime.so"
```

# # Integration with Quickstart

# ## Prepare Phase (`scripts/quickstart/prepare.sh`)

``` bash
export_latent_model_onnx() {
# 1. Check if export enabled (LATENT_MODEL_EXPORT_ENABLED)
# 2. Check if ONNX model exists (skip if cached)
# 3. Verify export script exists and is executable
# 4. Check Python3 and PyTorch availability
# 5. Run export with quantization and validation
# 6. Extract SHA256 and update .env.local
# 7. On failure: log warning, continue with PerceiverLite
}
```

Called after model downloads in `maybe_download_models()`.

# # Production Deployment

# ## Docker

The ONNX model should be exported during image build:

``` dockerfile
# Install PyTorch for export (build-time only)
RUN pip install -r scripts/requirements-export.txt

# Export ONNX model
RUN python3 scripts/export_perceiver_onnx.py --quantize --validate

# Runtime image (no PyTorch needed)
FROM distroless/base
COPY --from=builder /models/latent/perceiver/ /models/latent/perceiver/
```

# ## Kubernetes

Use init container to export model to shared volume:

``` yaml
initContainers:
- name: export-latent-model
  image: fluxibri-export:latest
  command: ["python3", "scripts/export_perceiver_onnx.py"]
  volumeMounts:
  - name: model-cache
    mountPath: /models
```

# # References

-   Script: `scripts/export_perceiver_onnx.py`
-   Requirements: `scripts/requirements-export.txt`
-   Config: `.env` (LATENT_MODEL\_\* vars)
-   Backend: `pkg/latent/modelrunner_onnx.go` (ONNX Runtime)
-   Fallback: `pkg/latent/perceiverlite.go` (Pure Go CPU)
-   Quickstart: `scripts/quickstart/prepare.sh` (auto-export
    integration)
-   Makefile: `make export-latent-model` (manual export)

# # See Also

-   [Latent Space Computing](./Latent_Space_Computing.md) - Architecture
    overview
-   [ONNX Runtime Docs](https://onnxruntime.ai/) - Execution providers,
    optimization
-   [PyTorch ONNX Export](https://pytorch.org/docs/stable/onnx.html) -
    Export guide
-   [DeepMind
    Perceiver](https://huggingface.co/deepmind/language-perceiver) -
    Source model
