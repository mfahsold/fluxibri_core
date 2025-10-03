---
title: "Latent Model ONNX Export"
summary: PyTorch→ONNX export pipeline for production latent reasoning
updated: 2025-10-03
---

# Latent Model ONNX Export

## Overview

Fluxibri's latent reasoning system supports two backends:
1. **ONNX Runtime** (production): GPU-accelerated inference with PyTorch-exported models
2. **PerceiverLite** (fallback): Pure Go CPU implementation (no dependencies)

This document covers the automatic PyTorch→ONNX export pipeline that enables production GPU acceleration.

## Quick Start

### Automatic Export (Quickstart)

The Quickstart automatically exports the ONNX model if PyTorch is available:

```bash
# Install PyTorch dependencies (optional)
pip install -r scripts/requirements-export.txt

# Run Quickstart - auto-exports ONNX model on first run (~2-3 minutes)
./scripts/quickstart.sh
```

If PyTorch is **not** installed, Quickstart gracefully skips export and uses PerceiverLite fallback.

### Manual Export

```bash
# Export manually (requires PyTorch)
make export-latent-model

# Or run script directly with options
python3 scripts/export_perceiver_onnx.py \
    --repo deepmind/language-perceiver \
    --output models/latent/perceiver/model.onnx \
    --quantize \
    --validate
```

## Architecture

### Export Pipeline

```
PyTorch Model (HuggingFace)
  ↓ download via transformers
PyTorch Weights (.safetensors)
  ↓ torch.onnx.export()
ONNX Model (dynamic shapes)
  ↓ onnxruntime.quantization (optional)
Quantized ONNX (INT8, ~75% smaller)
  ↓ cache with SHA256 stamp
Production Model (.onnx + .export_perceiver.stamp)
```

### Model Components

The export creates **two** ONNX models:

1. **Refine Model** (`model.onnx`):
   - Input: `panel` [batch_size, seq_len, embed_dim] - Panel embeddings
   - Output: `latent` [batch_size, latent_size, vector_dim] - Compressed latent
   - Function: Compress panel history to latent representation

2. **Decode Model** (`model.decode.onnx`):
   - Input: `latent` [batch_size, latent_size, vector_dim] - Latent representation
   - Output: `decoded` [batch_size, output_len, vocab_size] - Text logits/embeddings
   - Function: Generate text summary from latent state

### Fallback Behavior

```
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
```

## Configuration

### Environment Variables

```bash
# Enable/disable automatic export (default: enabled)
LATENT_MODEL_EXPORT_ENABLED=1

# Model configuration
LATENT_MODEL_REPO=deepmind/language-perceiver  # PyTorch-only repo
LATENT_MODEL_PATH=${MODEL_CACHE}/latent/perceiver/model.onnx
LATENT_DECODE_MODEL_PATH=  # Optional separate decode model

# ONNX Runtime configuration
LATENT_MODEL_PROVIDER=cpu  # cpu|cuda|tensorrt
LATENT_MODEL_THREADS=0     # 0 = auto
LATENT_MODEL_LATENT_SIZE=32
LATENT_MODEL_VECTOR_DIM=256

# SHA256 verification (auto-populated by export)
LATENT_MODEL_SHA256=
```

### Export Options

Script: `scripts/export_perceiver_onnx.py`

```bash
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

## Caching

Export results are cached to avoid redundant exports:

```bash
# Cache stamp file (contains SHA256 of exported model)
models/latent/perceiver/.export_perceiver.stamp

# Check cache status
if [ -f models/latent/perceiver/.export_perceiver.stamp ]; then
    echo "Model cached, skipping export"
fi

# Force re-export
python3 scripts/export_perceiver_onnx.py --force
```

## Performance

### Expected Gains (ONNX vs PerceiverLite)

| Backend        | Hardware | Latency | Throughput | Memory |
|----------------|----------|---------|------------|--------|
| PerceiverLite  | CPU      | ~50ms   | 20 req/s   | 8 MB   |
| ONNX (CPU)     | CPU      | ~20ms   | 50 req/s   | 12 MB  |
| ONNX (CUDA)    | GPU      | ~5ms    | 200 req/s  | 16 MB  |
| ONNX (TensorRT)| GPU      | ~3ms    | 300 req/s  | 20 MB  |

### Optimization: Quantization

```bash
# Export with INT8 quantization (recommended for CPU)
python3 scripts/export_perceiver_onnx.py --quantize

# Benefits:
# - 75% smaller model size (e.g., 400MB → 100MB)
# - 2x faster CPU inference
# - Minimal accuracy loss (<1% recall degradation)
```

## Troubleshooting

### Export Fails: Missing Dependencies

```
ERROR: Missing required dependency: No module named 'torch'
```

**Solution**: Install PyTorch dependencies:
```bash
pip install -r scripts/requirements-export.txt
```

### Export Fails: HuggingFace 401 Error

```
401 Client Error: Unauthorized
```

**Solution**: Login to HuggingFace:
```bash
huggingface-cli login
# Or set HF_TOKEN in .env
```

### Model Not Found: 404 Error

```
404 Client Error: Not Found for url: https://huggingface.co/deepmind/language-perceiver/resolve/main/model.onnx
```

**Expected**: DeepMind repo has only PyTorch weights, not ONNX. Export script downloads PyTorch and converts to ONNX automatically.

### ONNX Runtime Crashes

```
Segmentation fault (core dumped)
```

**Solution**: Check ONNX Runtime provider compatibility:
```bash
# Try CPU provider first
LATENT_MODEL_PROVIDER=cpu ./fluxibri up

# Check CUDA availability
nvidia-smi

# Try different provider
LATENT_MODEL_PROVIDER=cuda ./fluxibri up
```

## Integration with Quickstart

### Prepare Phase (`scripts/quickstart/prepare.sh`)

```bash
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

## Production Deployment

### Docker

The ONNX model should be exported during image build:

```dockerfile
# Install PyTorch for export (build-time only)
RUN pip install -r scripts/requirements-export.txt

# Export ONNX model
RUN python3 scripts/export_perceiver_onnx.py --quantize --validate

# Runtime image (no PyTorch needed)
FROM distroless/base
COPY --from=builder /models/latent/perceiver/ /models/latent/perceiver/
```

### Kubernetes

Use init container to export model to shared volume:

```yaml
initContainers:
- name: export-latent-model
  image: fluxibri-export:latest
  command: ["python3", "scripts/export_perceiver_onnx.py"]
  volumeMounts:
  - name: model-cache
    mountPath: /models
```

## References

- Script: `scripts/export_perceiver_onnx.py`
- Requirements: `scripts/requirements-export.txt`
- Config: `.env` (LATENT_MODEL_* vars)
- Backend: `pkg/latent/modelrunner_onnx.go` (ONNX Runtime)
- Fallback: `pkg/latent/perceiverlite.go` (Pure Go CPU)
- Quickstart: `scripts/quickstart/prepare.sh` (auto-export integration)
- Makefile: `make export-latent-model` (manual export)

## See Also

- [Latent Space Computing](./Latent_Space_Computing.md) - Architecture overview
- [ONNX Runtime Docs](https://onnxruntime.ai/) - Execution providers, optimization
- [PyTorch ONNX Export](https://pytorch.org/docs/stable/onnx.html) - Export guide
- [DeepMind Perceiver](https://huggingface.co/deepmind/language-perceiver) - Source model
