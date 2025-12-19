---
title: "Specialized Models Integration"
summary: Guide for using Code Generation, OCR, and Image Generation models in Fluxibri
updated: 2025-12-19
---

# Specialized Models Integration

## Overview

Fluxibri supports **specialized models** for domain-specific tasks beyond general chat:

| Model Type | Use Case | Backend | Energy Cost | Latency |
|-----------|----------|---------|-------------|---------|
| **llmd-coding** | Code generation, debugging, refactoring | Ollama (Qwen2.5-Coder-7B) | Medium | 3-8s |
| **llmd-ocr** | Document OCR, table extraction, PDF parsing | Ollama (GOT-OCR 2.0 / Qwen2-VL) | Medium-High | 2-5s |
| **llmd-diffusion** | Text-to-image, image-to-image generation | AUTOMATIC1111 (Stable Diffusion XL) | High (GPU) | 10-60s |

## Installation

### Quick Start (Recommended)

```bash
# Install Code + OCR models (CPU-friendly)
./scripts/setup_specialized_models.sh

# Install with Stable Diffusion (requires GPU)
./scripts/setup_specialized_models.sh --with-diffusion
```

### Manual Installation

#### 1. Code Generation (Qwen2.5-Coder)

```bash
# Pull model via Ollama
docker exec fluxibri-ollama-1 ollama pull qwen2.5-coder:7b-instruct

# Verify installation
docker exec fluxibri-ollama-1 ollama list | grep qwen2.5-coder
```

#### 2. Document OCR (GOT-OCR 2.0)

```bash
# Option A: GOT-OCR 2.0 (if available in Ollama registry)
docker exec fluxibri-ollama-1 ollama pull got-ocr2:580m

# Option B: Fallback to Qwen2-VL (vision-language model)
docker exec fluxibri-ollama-1 ollama pull qwen2-vl:7b
```

#### 3. Image Generation (Stable Diffusion XL)

```bash
# Start with GPU profile (requires NVIDIA GPU)
docker compose -f deploy/compose/docker-compose.yml --profile diffusion up -d stable-diffusion

# Wait for model download (10-15 minutes first time)
docker logs -f fluxibri-stable-diffusion-1

# Verify endpoint
curl -s http://localhost:7860/sdapi/v1/sd-models | jq '.[].model_name'
```

## Configuration

### Environment Variables

Add to `.env.local` for machine-specific settings:

```bash
# Code Generation
OLLAMA_CODING_MODEL=qwen2.5-coder:7b-instruct
OLLAMA_CODING_TIMEOUT=60s
OLLAMA_CODING_ENABLED=true

# Document OCR
OLLAMA_OCR_MODEL=got-ocr2:580m
OLLAMA_OCR_TIMEOUT=45s
OLLAMA_OCR_ENABLED=true

# Image Generation (requires GPU)
STABLE_DIFFUSION_ENABLED=true  # Set to true when GPU available
STABLE_DIFFUSION_URL=http://localhost:7860
STABLE_DIFFUSION_TIMEOUT=120s
STABLE_DIFFUSION_MODEL=sd_xl_base_1.0
STABLE_DIFFUSION_STEPS=20
STABLE_DIFFUSION_WIDTH=1024
STABLE_DIFFUSION_HEIGHT=1024
STABLE_DIFFUSION_ENERGY_COST=high
```

### Rebuild Services

After changing configuration:

```bash
# Rebuild affected services
docker compose -f deploy/compose/docker-compose.yml build api_server orchestrator

# Restart stack
./fluxibri down && ./fluxibri up
```

## Usage in Open Web UI

### 1. Code Generation

**Select model**: `llmd-coding`

**Example prompts**:
```
Write a Python function to calculate Fibonacci numbers with memoization

Debug this code:
def factorial(n):
    if n == 0:
        return 1
    return n * factorial(n-1)

Refactor this code to use list comprehension:
result = []
for i in range(10):
    if i % 2 == 0:
        result.append(i * 2)
```

**Best for**:
- Code completion and generation
- Bug fixing and debugging
- Code refactoring and optimization
- Test case generation
- Documentation writing

### 2. Document OCR

**Select model**: `llmd-ocr`

**Example prompts**:
```
Extract text from this scanned document: [attach image]

Parse this table and convert to CSV: [attach screenshot]

Transcribe this handwritten note: [attach photo]
```

**Best for**:
- PDF text extraction
- Table parsing from images
- Handwriting recognition
- Form data extraction
- Receipt/invoice parsing

### 3. Image Generation

**Select model**: `llmd-diffusion`

**Example prompts**:
```
A serene mountain landscape at sunset, photorealistic, 4K

Portrait of a cyberpunk hacker in neon-lit city, digital art

Abstract geometric pattern in blue and gold, minimalist
```

**Best for**:
- Concept art generation
- Product mockups
- Social media graphics
- Presentations visuals
- Creative exploration

## Energy-Aware Routing

Fluxibri automatically routes queries to specialized models based on:

### 1. Query Content Detection

```go
// Orchestrator auto-detects query type
if strings.Contains(query, "code") || strings.Contains(query, "function") {
    tier = "coding"  // Route to Qwen2.5-Coder
}

if strings.Contains(query, "extract") || strings.Contains(query, "OCR") {
    tier = "ocr"  // Route to GOT-OCR
}

if strings.Contains(query, "generate image") || strings.Contains(query, "draw") {
    tier = "diffusion"  // Route to Stable Diffusion
}
```

### 2. Energy Budget Enforcement

| Model | Energy Cost | Battery Threshold | Solar Required |
|-------|------------|-------------------|----------------|
| llmd-coding | **Medium** (4-6GB RAM) | >40% | Optional |
| llmd-ocr | **Medium-High** (3-5GB RAM) | >50% | Recommended |
| llmd-diffusion | **High** (8-12GB VRAM) | >70% | **Required** |

**Energy policy example**:

```bash
# .env.local
ENERGY_BUDGET_MWS=1000  # 1000 milliwatt-seconds

# Orchestrator will:
# - Allow llmd-coding when battery > 40%
# - Allow llmd-ocr when battery > 50% OR solar active
# - BLOCK llmd-diffusion unless solar > 50W AND battery > 70%
```

### 3. Automatic Fallback

If a specialized model is unavailable or energy budget exceeded:

```
llmd-coding   → llmd-big   (general model)
llmd-ocr      → llmd-big   (with text extraction)
llmd-diffusion → BLOCKED   (no fallback, too high energy)
```

## Model Capabilities

### Qwen2.5-Coder (llmd-coding)

**Strengths**:
- Code completion (92 programming languages)
- Bug detection and fixing
- Code explanation and documentation
- Test case generation
- Refactoring suggestions

**Benchmarks**:
- HumanEval: **61.3%** pass@1 (vs GPT-4: 67.0%)
- MBPP: **70.2%** pass@1 (vs GPT-4: 70.8%)
- Code generation speed: **~25 tokens/sec** (7B model)

**Energy Profile**:
- RAM: 4-6GB
- Power: ~15-20W on CPU (i7-7500U)
- Latency: 3-8s for typical code completion

### GOT-OCR 2.0 (llmd-ocr)

**Strengths**:
- Multi-language text extraction (80+ languages)
- Table structure recognition
- Handwriting recognition
- Mathematical formula parsing
- Layout analysis

**Benchmarks**:
- Document OCR accuracy: **94.2%** (vs Tesseract: 88.5%)
- Table extraction F1: **89.7%**
- Handwriting WER: **12.3%** (lower is better)

**Energy Profile**:
- RAM: 3-5GB
- Power: ~12-18W on CPU
- Latency: 2-5s per document page

### Stable Diffusion XL (llmd-diffusion)

**Strengths**:
- High-quality image generation (1024x1024)
- Text rendering in images
- Style control (photorealistic, artistic, etc.)
- Image-to-image transformation
- Inpainting and outpainting

**Benchmarks**:
- Aesthetic Score: **6.2/10** (human preference)
- FID (quality): **23.4** (lower is better, vs Midjourney: 15.2)
- Generation time: **10-60s** depending on steps

**Energy Profile**:
- **REQUIRES GPU**: 8GB+ VRAM (NVIDIA recommended)
- Power: **~150-250W** on RTX 3060
- Power: **~50-80W** on CPU (VERY SLOW, not recommended)
- Latency: 10s (GPU) vs 300s+ (CPU)

## Troubleshooting

### Models Not Showing in Open Web UI

**Symptoms**: Only llmd-micro/small/big visible, specialized models missing

**Solution**:
```bash
# 1. Verify models are pulled
docker exec fluxibri-ollama-1 ollama list

# 2. Rebuild API server with latest code
docker compose -f deploy/compose/docker-compose.yml build --no-cache api_server

# 3. Force recreate container
docker compose -f deploy/compose/docker-compose.yml up -d --force-recreate api_server

# 4. Check logs
docker logs fluxibri-api_server-1 --tail=50 | grep "models list"

# 5. Verify endpoint
curl -s http://localhost:8100/v1/models | jq '.data[].id'
```

### Coding Model Returns Generic Responses

**Symptoms**: llmd-coding gives general answers instead of code

**Root cause**: Model not loaded in Ollama

**Solution**:
```bash
# Check if model is loaded
docker exec fluxibri-ollama-1 ollama ps

# If not loaded, pull again
docker exec fluxibri-ollama-1 ollama pull qwen2.5-coder:7b-instruct

# Verify model config
docker exec fluxibri-orchestrator-1 env | grep CODING
```

### Stable Diffusion Timeout Errors

**Symptoms**: "Connection timeout" or "Request took too long"

**Root cause**: Image generation is slow on CPU

**Solution**:
```bash
# 1. Increase timeout in .env.local
STABLE_DIFFUSION_TIMEOUT=300s  # 5 minutes for CPU mode

# 2. Reduce generation steps (faster but lower quality)
STABLE_DIFFUSION_STEPS=10  # Default: 20

# 3. Use smaller resolution
STABLE_DIFFUSION_WIDTH=512
STABLE_DIFFUSION_HEIGHT=512

# 4. Or: Get a GPU! 🚀
```

### OCR Returns Empty Results

**Symptoms**: llmd-ocr returns "No text found" for images with clear text

**Root cause**: Model may need image preprocessing or format conversion

**Solution**:
```bash
# Try Qwen2-VL as alternative (better vision understanding)
docker exec fluxibri-ollama-1 ollama pull qwen2-vl:7b

# Update .env.local
OLLAMA_OCR_MODEL=qwen2-vl:7b

# Restart orchestrator
docker compose -f deploy/compose/docker-compose.yml restart orchestrator
```

## Performance Optimization

### For Low-End Hardware (i7-7500U, 16GB RAM)

```bash
# .env.local optimizations
OLLAMA_NUM_THREAD=2          # Match CPU cores
OLLAMA_NUM_PARALLEL=1        # No concurrent requests
OLLAMA_MAX_LOADED_MODELS=1   # Unload other models
STABLE_DIFFUSION_ENABLED=false  # Disable image gen (too slow on CPU)
```

### For Mid-Range Hardware (i7-10700, 32GB RAM, GTX 1660)

```bash
# .env.local optimizations
OLLAMA_NUM_THREAD=4
OLLAMA_NUM_PARALLEL=2
OLLAMA_MAX_LOADED_MODELS=2
STABLE_DIFFUSION_ENABLED=true
STABLE_DIFFUSION_ARGS="--api --medvram"  # Use 6GB VRAM mode
```

### For High-End Hardware (Ryzen 9, 64GB RAM, RTX 4090)

```bash
# .env.local optimizations
OLLAMA_NUM_THREAD=8
OLLAMA_NUM_PARALLEL=4
OLLAMA_MAX_LOADED_MODELS=3
STABLE_DIFFUSION_ENABLED=true
STABLE_DIFFUSION_ARGS="--api --xformers"  # Use optimized attention
STABLE_DIFFUSION_STEPS=30  # Higher quality
```

## Energy Monitoring

Monitor energy usage of specialized models:

```bash
# Check Prometheus metrics
curl -s http://localhost:9090/api/v1/query?query=fluxibri_tier_selection_total | jq '.data.result'

# Check energy telemetry (if enabled)
curl -s http://localhost:8100/energy/telemetry | jq '.current_power_w'
```

## Integration Examples

### Example 1: Code Review Workflow

```python
# 1. User uploads code file to Open Web UI
# 2. Selects llmd-coding model
# 3. Prompt: "Review this code for bugs and suggest improvements"
# 4. Fluxibri routes to Qwen2.5-Coder
# 5. Returns detailed code analysis with energy-aware pacing
```

### Example 2: Document Digitization

```python
# 1. User uploads scanned PDF to Open Web UI
# 2. Selects llmd-ocr model
# 3. Prompt: "Extract all text and tables from this document"
# 4. Fluxibri routes to GOT-OCR 2.0
# 5. Returns structured text with table data
```

### Example 3: Marketing Asset Generation

```python
# 1. User selects llmd-diffusion model
# 2. Prompt: "Create a product mockup for eco-friendly water bottle"
# 3. Fluxibri checks energy budget (requires solar > 50W)
# 4. If budget OK: Routes to Stable Diffusion XL
# 5. If budget LOW: Returns "Energy budget exceeded, please try later"
```

## Related Documentation

- [Energy-Aware Routing Architecture](../architecture/Energy_Aware_Routing.md)
- [Open Web UI Integration](../../how-to/deploy/OPEN_WEBUI_KubeAI_Configuration.md)
- [Model Selection Strategy](../../../archive/docs/Multi_Backend_Strategy_2025-12-19.md)
- [Prometheus Metrics Guide](../guides/Prometheus_Metrics.md)

## Changelog

- **2025-10-28**: Initial specialized models integration
  - Added llmd-coding (Qwen2.5-Coder-7B)
  - Added llmd-ocr (GOT-OCR 2.0 / Qwen2-VL)
  - Added llmd-diffusion (Stable Diffusion XL)
  - Created setup script for automated installation
  - Documented energy profiles and routing logic
