# BiRefNet Background Removal

High-quality background removal using [BiRefNet-HR](https://huggingface.co/ZhengPeng7/BiRefNet_HR).

## Quick Start

```bash
# Build (ROCm for AMD GPU)
./build.sh rocm

# Single image
docker run -v /path/to/images:/data birefnet:rocm input.jpg output.png

# Batch processing
docker run -v /path/to/images:/data birefnet:rocm input_dir/ output_dir/

# Use standard model (less VRAM, ~4GB vs ~10GB)
docker run -v /path/to/images:/data birefnet:rocm --model BiRefNet input.jpg output.png
```

## Models

| Model | VRAM | Resolution | Use Case |
|-------|------|------------|----------|
| BiRefNet_HR | ~10 GB | 2048×2048 | Best quality, 4K |
| BiRefNet | ~4 GB | 1024×1024 | Standard quality |
| BiRefNet-massive | ~6 GB | 1024×1024 | Complex scenes |

## Options

```
rmbg [OPTIONS] INPUT OUTPUT

Options:
  --model       Model variant (BiRefNet_HR, BiRefNet, BiRefNet-massive)
  --resolution  Processing resolution (default: auto based on model)
  --device      cuda/cpu (default: auto-detect)
```

## Images

- `birefnet:rocm` - AMD ROCm GPU (RX 7900 XTX etc.)
- `birefnet:cpu` - CPU only (multi-arch: amd64 + arm64)
