---
title: "Axera Compiler Research & Options"
summary: "How to find, access, or build model compilation tools for Axera NPU"
updated: 2025-10-27
---

## Executive Summary

**Finding the Axera Compiler** is challenging because:

1. **Official compiler** (axc, axm) is **proprietary and closed-source**
2. **No public Docker image** available officially
3. **Limited public documentation** on compilation workflow
4. **Academic/Commercial licenses** required from Axera

**However**, multiple paths exist:

- ✅ **Path 1**: Request from Axera (slow, bureaucratic)
- ✅ **Path 2**: Use Docker images shared by community (risky but available)
- ✅ **Path 3**: Reverse-engineer `.axmodel` format and create DIY compiler
- ✅ **Path 4**: Use Axera's official model zoo (pre-compiled models)

---

## Path 1: Official Axera Compiler Access

### How to Request

**Contact Axera directly:**
```
Website: https://www.axera-tech.com/
Email: support@axera-tech.com or contact@axera-tech.com
GitHub: https://github.com/AXERA-TECH

What to ask for:
- "Model compilation toolkit" or "AXC compiler"
- Academic or evaluation license
- Docker image with compilation tools
```

**What they typically provide:**
- `axc` or `axm` binary (model compiler)
- Documentation on ONNX → .axmodel conversion
- Example .axmodel files
- Licensing terms (usually free for evaluation/education)

**Timeline:** 2-7 days (depending on their response)

**What to include in request:**
```
Subject: Request for Axera Model Compilation Toolkit

Hello,

We are developing an open-source LLM inference framework (Fluxibri) 
and want to integrate Axera NPU support. We need:

1. Model compilation toolkit (axc/axm binary or Docker image)
2. Documentation on ONNX → .axmodel conversion workflow
3. Example compiled models (Mistral, Qwen, or similar)
4. Licensing information

Use case: Research on distributed inference optimization

Thank you,
[Your Name]
```

---

## Path 2: Community-Shared Docker Images

### How to Find Them

**Search locations:**
```bash
# Docker Hub
docker search axera
docker search axc-compiler

# GitHub Actions workflow files
# Search: "axc_compile" site:github.com
# Result: Some Axera repos may have CI/CD using the compiler

# Private registries (Chinese tech communities)
# - DaoCloud
# - Aliyun Container Registry
# - Tencent Cloud Container Registry
```

**Known reference (example, may be outdated):**
```bash
# This is a PLACEHOLDER - actual images may differ
docker pull axera/axc-compiler:latest
docker pull axera/llm-toolkit:latest
```

### Risks

⚠️ **WARNING**: Community-shared images may:
- Contain outdated compiler versions
- Lack proper licensing
- Include malicious code
- Stop working after Axera updates licensing

**Recommended**: Only use if from official Axera sources or verified community repos

---

## Path 3: Reverse-Engineer .axmodel Format + DIY Compiler

### Understanding .axmodel Format

**What we know from `main_api`:**

```bash
# main_api expects:
--template_filename_axmodel  tinyllama_l%d.axmodel
--filename_post_axmodel      tinyllama_post.axmodel
--tokens_embed               tokens.bin

# This suggests:
# 1. Multiple layer files (l0.axmodel, l1.axmodel, ... l21.axmodel)
# 2. Post-processing layer
# 3. Embedding table (binary)
```

**Hypothesis: .axmodel is likely:**
- Compiled/optimized IR (Intermediate Representation)
- Possibly ONNX with Axera-specific transformations
- NPU instruction bytecode or similar

**Tools to investigate:**

```bash
# 1. File format analysis
file tinyllama_l0.axmodel
hexdump -C tinyllama_l0.axmodel | head -50

# 2. String extraction
strings tinyllama_l0.axmodel | head -20

# 3. ONNX compatibility check (if .axmodel is ONNX-based)
python3 -c "import onnx; model = onnx.load('tinyllama_l0.axmodel')"
```

### DIY Approach Options

**Option A: ONNX → .axmodel wrapper (Intermediate)**

Create a Python wrapper that:
1. Takes ONNX model
2. Applies Axera-specific optimizations (quantization, NPU instructions)
3. Outputs .axmodel-compatible format

**Blocker:** Need to know the .axmodel binary format (reverse-engineering required)

**Option B: ONNX → C++ → cross-compile (Advanced)**

1. Convert ONNX to C++ code
2. Compile with Axera SDK flags
3. Generate NPU instructions

**Tools:**
```bash
# ONNX to C++ converters
- ONNX Runtime C++ Export
- TVM (Tensor Virtual Machine)
- GLOW compiler
```

**Option C: Use open-source compiler for similar arch**

Axera is ARM-based, so tools for ARM deployment may help:

```bash
# TVM for ARM deployment
pip install apache-tvm

# TinyCC for embedded compilation
sudo apt-get install tinycc

# GLOW for ahead-of-time compilation
git clone https://github.com/pytorch/glow
```

---

## Path 4: Pre-compiled Model Zoo

### Use Axera's Official Models

Axera publishes ready-to-use models on Hugging Face:

**Available models (pre-compiled .axmodel):**
- Qwen2.5-1.5B-Instruct
- Qwen2.5-7B-Instruct
- MiniCPM
- SmolLM2
- Llama3

**Access:**
```bash
huggingface-cli download AXERA-TECH/Qwen2.5-1.5B-Instruct --repo-type model
```

**Advantage:**
- ✅ No compiler needed
- ✅ Pre-optimized for NPU
- ✅ Officially supported
- ✅ Ready to run immediately

**Disadvantage:**
- ❌ Limited model selection
- ❌ No Mistral-7B officially supported by Axera

---

## Path 5: Create a Minimal Open-Source Compiler

### Concept: .axmodel Stub Generator

**Idea:**
Create a Python tool that converts ONNX to a stub .axmodel format:

```python
#!/usr/bin/env python3
"""
axmodel_compiler.py - Simple ONNX to .axmodel converter
Target: Axera NPU (experimental)
"""

import onnx
import struct
from pathlib import Path

class AxModelCompiler:
    def __init__(self, onnx_path):
        self.onnx_model = onnx.load(onnx_path)
        
    def compile(self, output_path):
        """Convert ONNX to .axmodel format"""
        
        # Step 1: Extract graph structure
        graph = self.onnx_model.graph
        
        # Step 2: Generate Axera IR
        # (Placeholder: would need format spec from Axera)
        axmodel_ir = self._onnx_to_axir(graph)
        
        # Step 3: Compile IR to bytecode
        axmodel_bytecode = self._axir_to_bytecode(axmodel_ir)
        
        # Step 4: Write .axmodel file
        with open(output_path, 'wb') as f:
            f.write(axmodel_bytecode)
            
    def _onnx_to_axir(self, graph):
        """Convert ONNX graph to Axera Intermediate Representation"""
        # TODO: Requires Axera format specification
        pass
    
    def _axir_to_bytecode(self, axir):
        """Compile IR to bytecode for NPU"""
        # TODO: Requires NPU instruction set specification
        pass
```

**Status:**
- 🔴 **Blocked**: Need official Axera format specification
- 🔴 **Blocked**: Need NPU instruction set documentation
- ⚠️ **Risk**: Reverse-engineering likely violates Axera IP

---

## Recommended Action Plan

### Week 1: Immediate (Parallel tracks)

**Track A - Contact Axera (Official)**
```bash
# Email support@axera-tech.com requesting:
# - Model compilation toolkit
# - Documentation on ONNX to .axmodel workflow
# - Evaluation/academic license

# Expected response: 2-7 days
```

**Track B - Use Pre-compiled Models (Interim)**
```bash
# Download Qwen2.5-1.5B from AXERA-TECH Hugging Face
# Set up PATH 1 from previous document
# Validate Fluxibri integration while waiting for Mistral compiler

# Timeline: 2-3 hours
# Benefit: Get working NPU demo while official tools arrive
```

**Track C - Research Community Resources (Exploration)**
```bash
# Search GitHub for Axera model compilation examples
# Check Chinese tech forums (if accessible)
# Look for academic papers on Axera compilation

# Timeline: 1-2 hours
# Benefit: May find shared resources or workarounds
```

### Week 2: Based on Responses

**If Axera provides compiler:**
- ✅ Use PATH 2 (Mistral-7B conversion)
- Follow their documentation
- Compile Mistral-7B to .axmodel
- Integrate into Fluxibri

**If no response + want Mistral:**
- Use PATH 4 (official Qwen models for demo)
- Continue requesting compiler from Axera
- Consider PATH 5 (DIY compiler) if motivated

**If find community Docker image:**
- ⚠️ Verify source and safety
- Test with non-production models first
- Use for benchmarking only

---

## Technical Deep Dive: Reverse-Engineering Attempts

### Step 1: Analyze Existing .axmodel Files (IF available)

```bash
# Get file type and header
xxd -l 256 tinyllama_l0.axmodel | head -20

# Expected output format markers:
# - Magic number (4 bytes)
# - Version (4 bytes)
# - Layer count (4 bytes)
# - Metadata section
# - Bytecode section
```

### Step 2: ONNX Model Preparation

```python
import onnx
from onnx import helper, TensorProto

# Load ONNX model
model = onnx.load("mistral-7b.onnx")

# Analyze graph
graph = model.graph
print(f"Inputs: {[inp.name for inp in graph.input]}")
print(f"Outputs: {[out.name for out in graph.output]}")
print(f"Nodes: {len(graph.node)}")

# Check for Axera-specific nodes (if any)
for node in graph.node:
    print(f"{node.op_type}: {node.name}")
```

### Step 3: Quantization & Optimization

```bash
# Tools that might produce .axmodel-compatible format:
# - ONNX Quantization
pip install onnxruntime-tools

# - TensorRT (NVIDIA, but concepts similar to Axera)
pip install tensorrt

# - Apache TVM
pip install apache-tvm
```

---

## Resources & References

### Official Axera

| Resource | URL | Status |
|----------|-----|--------|
| GitHub Organization | https://github.com/AXERA-TECH | ✅ Active |
| Hugging Face | https://huggingface.co/AXERA-TECH | ✅ Active |
| Main Website | https://www.axera-tech.com | ✅ Active |
| ax-llm repo | https://github.com/AXERA-TECH/ax-llm | ✅ Active |
| Support Email | support@axera-tech.com | ✅ Try it |

### Related Technologies

| Technology | Purpose | Usefulness |
|------------|---------|-----------|
| ONNX Runtime | Model conversion | ⭐⭐⭐ High |
| TVM/GLOW | Compiler IRs | ⭐⭐ Medium |
| ONNX Quantization | Model optimization | ⭐⭐ Medium |
| TensorRT | GPU compiler analogy | ⭐ Reference |

### Model Format Analysis Tools

```bash
# Install tools for format analysis
pip install onnx onnxruntime
pip install protobuf  # For ONNX binary format
apt-get install binutils  # For file analysis (file, strings, hexdump)
```

---

## Decision Tree: What Should You Do?

```
Need Mistral-7B on Axera NPU?
│
├─ YES, need it ASAP
│  └─ Use PATH 4 (pre-compiled Qwen) + email Axera
│     └─ Timeline: 2h (Qwen) + 2-7d (compiler response)
│
├─ YES, willing to wait for compiler
│  └─ Email Axera officially requesting toolkit
│     └─ Follow up with request after 3 days
│     └─ Timeline: 2-14 days
│
└─ YES, want to try DIY/community solutions
   ├─ Research community Docker images
   ├─ Attempt reverse-engineering .axmodel format
   └─ Timeline: 3-7 days (may not work)
```

---

## My Recommendation

### Best Overall Strategy (Balanced)

**Week 1:**
1. **Email Axera** (5 min) - Request compiler + Mistral support
2. **Set up Qwen2.5 1.5B** (2h) - Use pre-compiled models while waiting
3. **Document integration** (1h) - Create Fluxibri adapter for .axmodel format

**Week 2+:**
- Wait for Axera response
- If they provide compiler → compile Mistral-7B
- If no response → keep using Qwen or escalate
- If community image found → test carefully

### Fastest Path (Get Demo Working Today)

**Use Qwen2.5 1.5B** (PATH 4 from previous doc)
- 2-3 hours setup
- Full NPU simulation
- Real benchmarking possible
- Email Axera in parallel

### Most Ambitious Path (If You Have Time)

**Attempt reverse-engineering** .axmodel format:
- 3-5 days research
- May yield insights even if doesn't work
- Could help community
- Requires deep C++ and compiler knowledge

---

## Next Steps (Choose One)

**A) Official Route (RECOMMENDED)**
```bash
# Compose professional email to support@axera-tech.com
# Request compiler toolkit + evaluation license
# Set subject: "Llama.cpp Integration - Model Compilation Toolkit Request"
```

**B) Interim Demo (FAST)**
```bash
# Download Qwen2.5-1.5B from Hugging Face
# Set up Fluxibri integration
# Run benchmarks
# Email Axera in parallel
```

**C) Community Search (EXPLORATION)**
```bash
# Search GitHub for private repos with .axmodel files
# Check Docker Hub for community images
# Look for Chinese tech forums discussing compilation
```

**D) DIY Compiler (AMBITIOUS)**
```bash
# Start reverse-engineering .axmodel format
# Create basic ONNX → .axmodel converter
# Test with small models
# Share findings with community
```

What's your preference?

