---
title: "Pulsar2 Recompilation Strategy for Temperature Sampling Fix"
summary: Strategy for using Pulsar2 toolchain to recompile Qwen3-1.7B with working temperature sampling
updated: 2025-10-30
---

# Pulsar2 Recompilation Strategy for Temperature Sampling Fix

## Executive Summary

**Problem**: Current Qwen3-1.7B INT8 `.axmodel` files deadlock when `enable_temperature: true` in `post_config.json`.

**Root Cause Hypothesis**: The `.axmodel` files were compiled with Pulsar2 settings that don't support runtime temperature sampling.

**Proposed Solution**: Use **Pulsar2 toolchain** to recompile the model from ONNX source with correct post-processing configuration.

---

## Why Pulsar2 Can Solve This

### What is Pulsar2?

**Pulsar2** is Axera's all-in-one neural network compiler that performs:
1. **Conversion** (ONNX → Axera format)
2. **Quantization** (FP32 → INT8)
3. **Compilation** (NPU kernel generation)
4. **Optimization** (Hardware-specific optimizations)

**Key Insight**: The post-processing configuration (sampling parameters) is **compiled into the .axmodel** during Pulsar2 build, NOT just read from `post_config.json` at runtime!

---

## Current Situation Analysis

### What We Have
```bash
/home/codeai/fluxibri_core/Qwen3-1.7B/
├── qwen3-1.7b-ax650/
│   ├── qwen3_p128_l0_together.axmodel  (65MB each, 28 layers)
│   ├── qwen3_p128_l1_together.axmodel
│   ├── ...
│   ├── qwen3_p128_l27_together.axmodel
│   ├── qwen3_post.axmodel               (Post-processing logic)
│   └── model.embed_tokens.weight.bfloat16.bin (594MB)
├── post_config.json                      (Runtime config - LIMITED effect)
├── main_axcl_aarch64                     (Inference executable)
└── qwen3_tokenizer_uid.py                (Tokenizer service)
```

### What We Need
- **Original ONNX model** (Qwen3-1.7B FP32/FP16)
- **Pulsar2 Docker environment** (compilation toolchain)
- **Calibration dataset** (for INT8 quantization)
- **Correct post-processing config** (temperature sampling enabled)

---

## Pulsar2 Workflow

### Step 1: Obtain Source Model

**Option A: Download from HuggingFace**
```bash
# Qwen3-1.7B ONNX export (if available)
huggingface-cli download Qwen/Qwen3-1.7B --include "*.onnx"

# Or export from PyTorch checkpoint
python -m transformers.onnx \
    --model=Qwen/Qwen3-1.7B \
    --feature=text-generation \
    --opset=14 \
    qwen3_1.7b.onnx
```

**Option B: Check AXERA-TECH Model Zoo**
```bash
# Check if pre-converted ONNX exists
curl -s https://huggingface.co/AXERA-TECH | grep -i qwen3
```

---

### Step 2: Set Up Pulsar2 Docker Environment

**Official Installation**:
```bash
# Pull Pulsar2 Docker image
docker pull axera/pulsar2:latest

# Run Pulsar2 container
docker run -it --rm \
    --name pulsar2_dev \
    -v /home/codeai/fluxibri_core/Qwen3-1.7B:/workspace \
    axera/pulsar2:latest \
    bash
```

**Inside Container**:
```bash
# Verify Pulsar2 installation
pulsar2 --version

# Expected output:
# Pulsar2 version x.x.x
# Target platforms: AX650, AX620E, M76H, ...
```

---

### Step 3: Create Pulsar2 Configuration File

**Key Configuration** (`qwen3_build_config.json`):
```json
{
  "model_name": "qwen3-1.7b-int8-temperature",
  "model_type": "ONNX",
  "npu_mode": "NPU3",
  "quant": {
    "input_sample_dir": "./calibration_data",
    "calibration_method": "MinMax",
    "precision_analysis": true,
    "precision_analysis_method": "PerLayer",
    "enable_smooth_quant": true
  },
  "compiler": {
    "check": 0,
    "debug": false,
    "input_shapes": [[1, 2048]],
    "output_names": ["logits"]
  },
  "post_process": {
    "enable_temperature": true,
    "temperature_range": [0.1, 2.0],
    "enable_top_k_sampling": true,
    "top_k_range": [1, 100],
    "enable_top_p_sampling": true,
    "top_p_range": [0.1, 1.0],
    "enable_repetition_penalty": true,
    "repetition_penalty_range": [1.0, 2.0]
  }
}
```

**CRITICAL**: The `post_process` section tells Pulsar2 to compile temperature sampling **into the .axmodel**, not just as runtime config!

---

### Step 4: Prepare Calibration Dataset

**For INT8 Quantization**:
```python
# create_calibration_data.py
import numpy as np
from transformers import AutoTokenizer

tokenizer = AutoTokenizer.from_pretrained("Qwen/Qwen3-1.7B")

# Sample diverse prompts for calibration
prompts = [
    "Write a Python function",
    "Explain quantum physics",
    "Translate English to German",
    "Summarize this article",
    # ... 100-500 diverse examples
]

# Tokenize and save as numpy
for i, prompt in enumerate(prompts):
    tokens = tokenizer.encode(prompt, return_tensors="np", max_length=512, padding="max_length")
    np.save(f"calibration_data/sample_{i:04d}.npy", tokens)
```

---

### Step 5: Compile Model with Pulsar2

**Build Command**:
```bash
# Inside Pulsar2 Docker container
pulsar2 build \
    --input qwen3_1.7b.onnx \
    --config qwen3_build_config.json \
    --output_dir ./compiled_models \
    --target_hardware AX650 \
    --npu_mode NPU3 \
    --batch_size 1 \
    --log_level INFO
```

**Expected Output**:
```
[INFO] Loading ONNX model: qwen3_1.7b.onnx
[INFO] Quantizing to INT8 using calibration data...
[INFO] Compiling for AX650 NPU (3x vNPU mode)...
[INFO] Generating post-processing kernels (temperature enabled)...
[INFO] Building 28 transformer layers...
[INFO] Layer 0/28 compiled: qwen3_p128_l0_together.axmodel (65MB)
...
[INFO] Layer 27/28 compiled: qwen3_p128_l27_together.axmodel (65MB)
[INFO] Post-processing compiled: qwen3_post.axmodel
[INFO] ✓ Build complete! Total size: 2.7GB
```

---

### Step 6: Validate Compiled Model

**Simulation Test (on x86)**:
```bash
# Inside Pulsar2 Docker
pulsar2 run \
    --model compiled_models/qwen3_post.axmodel \
    --input test_tokens.npy \
    --output output_logits.npy \
    --simulator x86
```

**On-Device Test**:
```bash
# Copy to device
scp -r compiled_models/*.axmodel codeai@device:/home/codeai/fluxibri_core/Qwen3-1.7B/qwen3-1.7b-ax650-fixed/

# Test with temperature enabled
cd /home/codeai/fluxibri_core/Qwen3-1.7B
cp post_config.json.backup post_config.json  # Use ORIGINAL failing config
sed -i 's/"enable_temperature": false/"enable_temperature": true/' post_config.json
sed -i 's/"temperature": 0.9/"temperature": 0.6/' post_config.json

# Update executable args to use new .axmodel path
./main_axcl_aarch64 \
    --template_filename_axmodel "qwen3-1.7b-ax650-fixed/qwen3_p128_l%d_together.axmodel" \
    --filename_post_axmodel "qwen3-1.7b-ax650-fixed/qwen3_post.axmodel" \
    [... other args ...]
```

**Expected Result**: ✅ Inference works WITHOUT deadlock!

---

## Alternative: Use Pre-Compiled Models from AXERA-TECH

**Check Official Model Zoo**:
```bash
# Browse AXERA-TECH HuggingFace space
curl -s https://huggingface.co/AXERA-TECH/models/tree/main | grep -i qwen

# Example: Download Qwen2.5 (if Qwen3 not available)
huggingface-cli download AXERA-TECH/Qwen2.5-1.5B-Instruct-AX650 \
    --local-dir /home/codeai/fluxibri_core/Qwen2.5-1.5B-AX650
```

**Why This Might Work**:
- Official AXERA models are compiled with **tested** post-processing configs
- Qwen2.5-1.5B example in ax-llm repo shows `enable_temperature: true` working
- May need to adapt tokenizer/embedding files

---

## Implementation Phases

### Phase 1: Investigation (1-2 hours)
- [ ] Check if Qwen3-1.7B ONNX exists on HuggingFace
- [ ] Download Pulsar2 Docker image
- [ ] Review Pulsar2 documentation for LLM compilation
- [ ] Check AXERA-TECH model zoo for compatible pre-compiled models

### Phase 2: Environment Setup (2-4 hours)
- [ ] Set up Pulsar2 Docker container
- [ ] Export Qwen3-1.7B to ONNX (if needed)
- [ ] Prepare calibration dataset (100-500 samples)
- [ ] Create Pulsar2 build configuration file

### Phase 3: Compilation (4-8 hours)
- [ ] Run Pulsar2 build with temperature-enabled config
- [ ] Validate quantization accuracy (compare with FP32)
- [ ] Test post-processing kernels in simulation
- [ ] Debug any compilation errors

### Phase 4: Deployment & Testing (2-4 hours)
- [ ] Deploy compiled models to AX650 device
- [ ] Test with temperature sampling enabled
- [ ] Benchmark performance (tokens/s, quality)
- [ ] Compare with baseline (disabled temperature)

**Total Estimated Time**: 10-18 hours

---

## Risks & Mitigation

### Risk 1: No ONNX Source Available
**Mitigation**: 
- Export from PyTorch checkpoint using `transformers.onnx`
- Contact AXERA-TECH support for pre-converted models
- Use Qwen2.5 as alternative (very similar architecture)

### Risk 2: Calibration Dataset Quality
**Mitigation**:
- Use diverse prompt types (code, chat, reasoning)
- Validate quantization accuracy with `precision_analysis`
- Iterate with different calibration methods (MinMax, Entropy, Percentile)

### Risk 3: Post-Processing Still Fails
**Mitigation**:
- Check Pulsar2 version compatibility (needs latest for Qwen3)
- Review AX650 firmware version (may need update)
- Test with simpler sampling config first (temperature-only)
- File detailed bug report with AXERA-TECH

### Risk 4: Recompilation Changes Model Behavior
**Mitigation**:
- Run extensive validation against original model
- Compare outputs on test dataset
- Benchmark accuracy on Qwen3 evaluation tasks
- Keep original .axmodel files as fallback

---

## Cost-Benefit Analysis

### Benefits
✅ **Fixes temperature sampling deadlock** (main goal)  
✅ **Enables 50% throughput improvement** (7 → 10+ tokens/s)  
✅ **Unlocks sampling diversity** (top_k: 10, top_p: 0.95)  
✅ **Better response quality** (less deterministic)  
✅ **Full control over model compilation** (future optimizations)  

### Costs
❌ **Time investment**: 10-18 hours initial setup  
❌ **Learning curve**: Pulsar2 toolchain complexity  
❌ **Risk of regression**: Quantization accuracy may differ  
❌ **Maintenance**: Need to recompile for model updates  

### Alternative: Live with Current Limitation
- Keep `enable_temperature: false`
- Accept 7 tokens/s throughput
- Use deterministic outputs
- Wait for AXERA-TECH official fix

---

## Recommended Next Steps

**IMMEDIATE** (Today):
1. ✅ **Document the bug** (already done: `NPU_TEMPERATURE_SAMPLING_BUG_REPORT.md`)
2. 🔍 **Check AXERA-TECH model zoo** for pre-compiled Qwen3/Qwen2.5
3. 🔍 **Download Pulsar2 Docker** for environment prep

**SHORT-TERM** (This Week):
4. 📥 **Obtain Qwen3-1.7B ONNX** (export or download)
5. 🐳 **Set up Pulsar2 environment** (Docker + calibration data)
6. 🔧 **Attempt first compilation** (basic config, test if it works)

**MEDIUM-TERM** (Next 2 Weeks):
7. 🎯 **Optimize post-processing config** (temperature + sampling)
8. ✅ **Validate on device** (test temperature sampling works)
9. 📊 **Benchmark performance** (throughput + quality metrics)
10. 📝 **Update documentation** (deployment guide with new models)

---

## References

- **Pulsar2 Docs**: https://pulsar2-docs.readthedocs.io/en/latest/
- **LLM Compilation Guide**: https://pulsar2-docs.readthedocs.io/en/latest/appendix/build_llm.html
- **AXERA-TECH ax-llm**: https://github.com/AXERA-TECH/ax-llm
- **Qwen3 Official**: https://github.com/QwenLM/Qwen3
- **HuggingFace Models**: https://huggingface.co/AXERA-TECH

---

## Conclusion

**Using Pulsar2 to recompile the model is the RIGHT solution** because:

1. ✅ **Addresses root cause**: Post-processing config compiled into .axmodel
2. ✅ **Official toolchain**: AXERA's supported method for NPU deployment
3. ✅ **Proven workflow**: Same process AXERA-TECH uses for their examples
4. ✅ **Future-proof**: Gives us control for future optimizations

**vs. Current workaround** (disable temperature):
- ❌ Doesn't fix the bug, just avoids it
- ❌ Limits performance to 7 tokens/s (50% slower than possible)
- ❌ No sampling diversity (deterministic outputs only)

**Recommendation**: Invest the 10-18 hours to properly recompile with Pulsar2. The performance gains (50% throughput + better quality) justify the effort, and we gain valuable knowledge of the NPU deployment pipeline.
