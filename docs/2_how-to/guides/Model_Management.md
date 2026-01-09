---
title: "Model Management Guide"
updated: 2026-01-09
---

# Model Management Guide

This comprehensive guide covers model selection, downloading,
configuration, and best practices for managing LLM models in Fluxibri.

# # Table of Contents

-   [Model Overview](#model-overview)
-   [Downloading Models](#downloading-models)
-   [Configuration](#configuration)
-   [Model Selection by Tier](#model-selection-by-tier)
-   [Best Practices](#best-practices)
-   [Troubleshooting](#troubleshooting)

# # Model Overview

Fluxibri relies on open-source models optimized for local workloads. The
system uses different model sizes for different worker tiers to balance
quality and performance.

# ## Core Models

  -------------------------------------------------------------------------------------------
  Model                   Parameters      Context Length       License      Use Case
  ----------------------- --------------- -------------------- ------------ -----------------
  TinyLlama‑1.1B Chat     1.1B            2K                   Apache 2.0   Micro worker:
                                                                            lightning-fast
                                                                            sanity checks and
                                                                            pipeline smoke
                                                                            tests

  Phi‑3.5-mini-Instruct   3.8B            8K                   MIT          Small worker:
                                                                            compact
                                                                            general-purpose
                                                                            assistant for
                                                                            laptops

  Mistral‑7B Instruct     7B              8K                   Apache 2.0   Big worker &
  v0.2                                                                      llama-server
                                                                            default: balanced
                                                                            latency
                                                                            vs. quality

  Meta-Llama‑3.1‑8B       8B              128K                 Llama 3      Quality
  Instruct                                                     Community    benchmarking and
                                                                            extended context
                                                                            experiments

  Qwen2.5‑7B Instruct     7B              32K                  Apache 2.0   Multilingual
                                                                            assistant with
                                                                            32K context
                                                                            (German, English,
                                                                            more)

  Qwen2.5-Coder‑7B        7B              32K                  Apache 2.0   Coding-focused
  Instruct                                                                  reasoning for
                                                                            refactors and
                                                                            codegen

  DeepSeek-Coder‑6.7B     6.7B            16K                  MIT          Alternative
  Instruct                                                                  coding assistant
                                                                            with different
                                                                            style/biases

  MiniLM‑L6‑v2            33M             ---                  Apache 2.0   Context builder:
                                                                            384-dimensional
                                                                            sentence
                                                                            embeddings
  -------------------------------------------------------------------------------------------

# ## Worker Tier Assignment

-   **Micro worker**: TinyLlama‑1.1B Chat -- default for quick smoke
    tests and latency probes
-   **Small worker**: Phi‑3.5-mini-Instruct -- compact assistant for
    CPU-first laptops
-   **Big worker / llama-server**: Mistral‑7B Instruct v0.2 --
    general-purpose production baseline
-   **Extended / benchmarking**: Meta-Llama‑3.1‑8B Instruct -- evaluates
    long-context and quality improvements
-   **Multilingual**: Qwen2.5‑7B Instruct -- 32K context with strong
    German/English coverage
-   **Coding**: Qwen2.5-Coder‑7B + DeepSeek-Coder‑6.7B -- complementary
    reasoning styles for code work
-   **Context builder**: MiniLM‑L6‑v2 (33M) - Fast embeddings

Weights are sourced from curated GGUF conversions on Hugging Face.
`.env.example` ships with ready-to-use repositories for TinyLlama,
Phi‑3.5, Mistral‑7B, Meta-Llama‑3.1‑8B, Qwen2.5 (assistant + coder),
DeepSeek-Coder‑6.7B, and Gemma‑2‑9B.

**Takeaway**: With these sizes you can host a full stack on commodity
hardware.

# # Downloading Models

Fluxibri stores model weights outside the repository. Models are fetched
automatically when needed, but you can also download them manually.

# ## Automatic Download

The easiest way is to let the system download models automatically:

``` bash
# During stack build
./fluxibri devstack --build

# During stack start
./fluxibri up
```

Both commands fetch any missing files automatically, including ONNX
weights when that backend is selected.

# ## Manual Download

Use the `fluxibri model env` command to manually download and manage
models:

``` bash
# Download all configured models
./fluxibri model env

# Download with verbose output
./fluxibri model env --verbose

# Download after changing repository IDs
./fluxibri model env --download
```

The command downloads archives via HTTPS and places them under the
configured paths (`SMALL_MODEL_PATH`, `MICRO_MODEL_PATH`,
`BIG_MODEL_PATH`).

# ## Download Process

1.  **Check cache**: The system first checks `${MODEL_CACHE}` for
    existing files
2.  **Mount shared storage**: If `MODEL_CACHE_SERVER` is defined, mounts
    the network share
3.  **Download**: Downloads missing files via HTTPS with automatic
    resume support
4.  **Symlink**: Creates symlinks when path variables include filenames
5.  **Validate**: Verifies architecture compatibility with
    `--check-architecture`

# ## Data Flow Diagram

``` mermaid
flowchart LR
    Start[Model Request] --> Cache{In Cache?}
    Cache -->|Yes| Link[Create Symlink]
    Cache -->|No| Network{Network Share?}
    Network -->|Yes| Mount[Mount Share]
    Network -->|No| Download[HTTPS Download]
    Mount --> Check{File Exists?}
    Check -->|Yes| Link
    Check -->|No| Download
    Download --> Resume{Partial File?}
    Resume -->|Yes| RangeReq[HTTP Range Request]
    Resume -->|No| FullDL[Full Download]
    RangeReq --> Link
    FullDL --> Link
    Link --> Validate[Verify Architecture]
    Validate --> Done[Ready to Use]

    style Cache fill:#e1f5fe
    style Download fill:#fff3e0
    style Link fill:#e8f5e9
    style Done fill:#c8e6c9
```

# ## Authentication

If a repository requires authentication, set `HF_TOKEN` in your
environment:

``` bash
# In .env or .env.local
HF_TOKEN=hf_YourTokenHere
HUGGINGFACE_TOKEN=${HF_TOKEN}  # Alias for compatibility
```

The command injects this token into the clone URL to avoid interactive
prompts. Ensure the token has read access to each repository.

# ## Resumable Downloads

Downloads resume automatically using HTTP range requests. If a download
is interrupted, simply rerun the command to continue where it left off.

``` bash
# Download interrupted? Just run again
./fluxibri model env
```

# # Configuration

Models are configured through environment variables in `.env` or
`.env.local`.

# ## Basic Configuration

``` bash
# Model cache directory (default: ./models)
MODEL_CACHE="$HOME/fluxibri-models"

# Model repositories (Hugging Face format)
MICRO_MODEL_REPO=TheBloke/TinyLlama-1.1B-Chat-v1.0-GGUF
SMALL_MODEL_REPO=lm-kit/phi-3.5-mini-3.8b-instruct-gguf
BIG_MODEL_REPO=TheBloke/Mistral-7B-Instruct-v0.2-GGUF
# Optional extras shipped in .env.example
LLAMA31_MODEL_REPO=bartowski/Meta-Llama-3.1-8B-Instruct-GGUF
QWEN25_MODEL_REPO=bartowski/Qwen2.5-7B-Instruct-GGUF
CODER_MODEL_REPO=bartowski/Qwen2.5-Coder-7B-Instruct-GGUF
CODER_ALT_MODEL_REPO=TheBloke/deepseek-coder-6.7B-instruct-GGUF

# Model file paths (auto-populated by download)
MICRO_MODEL_PATH=${MODEL_CACHE}/tinyllama-1.1b-chat/tinyllama-1.1b-chat-v1.0.Q4_K_M.gguf
SMALL_MODEL_PATH=${MODEL_CACHE}/phi-3.5-mini-instruct/Phi-3.5-mini-Instruct-Q4_K_M.gguf
BIG_MODEL_PATH=${MODEL_CACHE}/mistral-7b-instruct-v0.2/mistral-7b-instruct-v0.2.Q4_K_M.gguf
# LLAMA31_MODEL_PATH=${MODEL_CACHE}/meta-llama-3.1-8b-instruct/Meta-Llama-3.1-8B-Instruct-Q4_K_M.gguf
# QWEN25_MODEL_PATH=${MODEL_CACHE}/qwen2.5-7b-instruct/Qwen2.5-7B-Instruct-Q4_K_M.gguf
# CODER_MODEL_PATH=${MODEL_CACHE}/qwen2.5-coder-7b-instruct/Qwen2.5-Coder-7B-Instruct-Q4_K_M.gguf
# CODER_ALT_MODEL_PATH=${MODEL_CACHE}/deepseek-coder-6.7b-instruct/deepseek-coder-6.7b-instruct.Q4_K_M.gguf
```

# ## Path Aliases

For compatibility, Fluxibri supports path aliases:

``` bash
# Aliases for common models (keeps backwards-compat variable names)
MICRO_PATH=${MODEL_CACHE}/tinyllama-1.1b-chat
PHI3_PATH=${MODEL_CACHE}/phi-3.5-mini-instruct
MISTRAL_PATH=${MODEL_CACHE}/mistral-7b-instruct-v0.2
LLAMA31_PATH=${MODEL_CACHE}/meta-llama-3.1-8b-instruct
QWEN25_PATH=${MODEL_CACHE}/qwen2.5-7b-instruct
QWEN25_CODER_PATH=${MODEL_CACHE}/qwen2.5-coder-7b-instruct
DEEPSEEK_CODER_PATH=${MODEL_CACHE}/deepseek-coder-6.7b-instruct
```

# ## Advanced Configuration

``` bash
# Skip model verification during devstack (for placeholder weights)
SKIP_MODEL_VERIFY=1

# Verbose download output
VERBOSE_MODEL_DOWNLOAD=1

# Custom model cache location
MODEL_CACHE="/mnt/fast-ssd/fluxibri-models"
```

# ## Using config.toml

For persistent values, use `config.toml` instead of `.env`:

``` toml
# config.toml - Keep .env read-only
SMALL_MODEL_REPO = "my-org/tiny-model"
MICRO_MODEL_REPO = "my-org/micro-model"
```

# ## Docker Compose Integration

`deploy/compose/docker-compose.yml` mounts `./models` into the
containers. The variables in `.env.example` align `${MODEL_CACHE}` with
those volume paths so model paths resolve correctly.

Create the directory or adjust the volume mapping when using a different
location:

``` bash
# Ensure models directory exists
mkdir -p models

# Or adjust volume mapping in docker-compose.yml
volumes:
  - /custom/path:/models
```

# ## Shared Model Directory

When multiple nodes should reuse the same weights, store them on a
network share:

``` bash
# Set network share location
MODEL_CACHE_SERVER=raspi:/srv/fluxshare/models

# Mount the share (requires sudo if not already mounted)
bash scripts/mount_model_cache.sh
```

The script creates the mountpoint and mounts the share automatically.
Logs are written to `logs/mount_cache.log`.

If the path contains spaces, wrap the value in quotes:

``` bash
MODEL_CACHE="/mnt/Shared Models"
```

# # Model Selection by Tier

Choose models based on your worker tier and resource constraints.

# ## Pico Tier (≤ 3B Parameters)

Best for: Ultra-low resource environments, Raspberry Pi, quick tests

  ------------------------------------------------------------------------------------------
  Model                                Parameters                 Highlights
  ------------------------------------ -------------------------- --------------------------
  meta-llama/Llama-3.2-1B-Instruct     1B                         Latest Llama, great
                                                                  efficiency

  google/gemma-2-2b-it                 2B                         Multilingual support

  Qwen/Qwen2.5-1.5B-Instruct           1.5B                       EN/ZH assistant

  microsoft/phi-2                      2.7B                       Strong reasoning

  TinyLlama/TinyLlama-1.1B-Chat-v1.0   1.1B                       Fallback option
  ------------------------------------------------------------------------------------------

**Recommended**: `meta-llama/Llama-3.2-1B-Instruct` for best
quality/size ratio

# ## Micro Tier (4-8B Parameters)

Best for: Balanced performance, general-purpose workloads

  Model                                Parameters   Highlights
  ------------------------------------ ------------ -----------------------------
  meta-llama/Llama-3.1-8B-Instruct     8B           Excellent general assistant
  mistralai/Mistral-7B-Instruct-v0.3   7B           Proven allrounder
  Qwen/Qwen2.5-7B-Instruct             7B           Multilingual capabilities
  google/gemma-2-7b-it                 7B           Google's chat model
  microsoft/Phi-3.5-mini-instruct      3.8B         Efficient assistant

**Recommended**: `mistralai/Mistral-7B-Instruct-v0.3` (current default)

# ## Mini Tier (9-20B Parameters)

Best for: High-quality inference, sufficient RAM available

  -------------------------------------------------------------------------------------------
  Model                                 Parameters                 Highlights
  ------------------------------------- -------------------------- --------------------------
  meta-llama/Llama-3.1-13B-Instruct     13B                        Strong general
                                                                   capabilities

  Qwen/Qwen2.5-14B-Instruct             14B                        Multilingual powerhouse

  deepseek-ai/DeepSeek-R1-Distill-14B   14B                        Reasoning-focused
  -------------------------------------------------------------------------------------------

**Recommended**: `meta-llama/Llama-3.1-13B-Instruct` for best overall
quality

# ## Big Tier (≥ 20B Parameters)

Best for: Maximum quality, GPU or high-end CPU

  Model                                  Parameters   Highlights
  -------------------------------------- ------------ --------------------------
  meta-llama/Llama-3.1-70B-Instruct      70B          State-of-the-art quality
  Qwen/Qwen2.5-72B-Instruct              72B          Multilingual flagship
  mistralai/Mixtral-8x7B-Instruct-v0.1   8x7B MoE     Mixture of experts

**Recommended**: `meta-llama/Llama-3.1-70B-Instruct` (requires
significant resources)

See [Model Candidate Shortlist](Model_Candidate_Shortlist.md) for the
complete list of 50+ evaluated models.

# # Best Practices

# ## Download Best Practices

1.  **Use resume-capable downloads**: Always use
    `huggingface_hub.snapshot_download()` with `resume_download=True`
2.  **Enable faster transfers**: Set `HF_HUB_ENABLE_HF_TRANSFER=1` for
    improved throughput
3.  **Centralize cache**: Store files in `FLUXIBRI_MODEL_DIR` so
    multiple workers reuse the cache
4.  **Verify after download**: Run
    `go run ./cmd/verify_models --check-architecture` to validate

# ## Loading Best Practices

1.  **Use device_map**: Transformers can automatically split weights
    across devices:

    ``` python
    model = AutoModelForCausalLM.from_pretrained(
        repo,
        device_map="auto",
        torch_dtype=torch.float16
    )
    ```

2.  **Apply quantization**: Use half precision or bitsandbytes to reduce
    memory:

    ``` python
    model = AutoModelForCausalLM.from_pretrained(
        repo,
        load_in_8bit=True,
        device_map="auto"
    )
    ```

3.  **Register with orchestrator**: Ensure each `LoadedModel` is
    registered with its tokenizer for proper routing

# ## Storage Best Practices

1.  **External storage**: Keep models outside the repository to prevent
    editor slowdowns
2.  **SSD preferred**: Use fast storage (SSD/NVMe) for model cache when
    possible
3.  **Network shares**: Use NFS/SMB for multi-node setups
4.  **Writable directory**: Ensure `MODEL_CACHE` directory is writable

# ## Memory Planning

Consult [Memory Requirements](Memory_Requirements.md) for RAM and disk
size estimates:

-   **Pico models**: \~2-4 GB RAM
-   **Micro models**: \~4-10 GB RAM
-   **Mini models**: \~10-25 GB RAM
-   **Big models**: \~30-80+ GB RAM (GPU recommended)

# # Troubleshooting

# ## Problem: Model Download Fails

**Symptoms**: `401 Unauthorized` or `403 Forbidden` errors

**Solution**:

``` bash
# Verify HF token is set
echo $HF_TOKEN

# Login to Hugging Face CLI
huggingface-cli login

# Or set token directly
echo "HF_TOKEN=hf_YourTokenHere" >> .env.local

# Verify token works
hf auth whoami
```

# ## Problem: Path Issues with `/fluxibri-models/...`

**Symptoms**: Paths begin with `/fluxibri-models/` instead of full path

**Cause**: `.env` contains `MODEL_CACHE="$HOME/fluxibri-models"` but
loader doesn't expand `$HOME`

**Solution**:

``` bash
# Option 1: Override in .env.local (recommended)
echo "MODEL_CACHE=$HOME/fluxibri-models" >> .env.local

# Option 2: Quickstart auto-fixes this during prepare
./scripts/quickstart.sh --prepare-only
```

Quickstart automatically writes absolute paths to `.env.local` when it
detects `/fluxibri-models/` patterns.

# ## Problem: Model Not Found

**Symptoms**: Worker fails to load model file

**Solution**:

``` bash
# Check if file exists
ls -lh "${SMALL_MODEL_PATH}"

# Re-download if missing
./fluxibri model env --download

# Verify paths in environment
./fluxibri env show | grep MODEL
```

# ## Problem: Architecture Mismatch

**Symptoms**: `undefined symbol` or segmentation faults

**Solution**:

``` bash
# Verify model architecture
go run ./cmd/verify_models --check-architecture

# Rebuild llama.cpp libraries
scripts/setup_llama_cpp.sh --arch amd64,arm64 --force
source local_env/llama_env.sh

# Rebuild CLI
go build -tags llama -o fluxibri ./cmd/fluxibri
```

# ## Problem: Insufficient Disk Space

**Symptoms**: Download fails partway through

**Solution**:

``` bash
# Check available space
df -h "${MODEL_CACHE}"

# Clean old model files if needed
rm -rf "${MODEL_CACHE}"/*.partial

# Use a larger disk
export MODEL_CACHE="/mnt/large-disk/fluxibri-models"
./fluxibri model env --download
```

# ## Problem: Slow Downloads

**Symptoms**: Model downloads taking excessive time

**Solution**:

``` bash
# Enable fast transfers
export HF_HUB_ENABLE_HF_TRANSFER=1

# Use mirror if available
export HF_ENDPOINT=https://hf-mirror.com

# Download during off-peak hours
# Or use a machine with better network connectivity
```

# # See Also

-   [Developer Onboarding](../dev/Developer_Onboarding.md) -
    Initial setup
-   [Environment Variables
    Reference](../../3_reference/Environment_Variables_Complete.md) - Complete
    variable list
-   [Model Candidate Shortlist](Model_Candidate_Shortlist.md) -
    Evaluated models by tier
-   [Model Metrics](../concepts/Model_Metrics.md) - Performance
    benchmarks
-   [Memory Requirements](Memory_Requirements.md) - RAM and disk
    estimates

------------------------------------------------------------------------

**Last Updated**: 2025-10-01 **Maintainer**: Fluxibri Core Team
