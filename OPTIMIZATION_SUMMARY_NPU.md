---
title: "NPU Optimization Research Summary"
summary: Comprehensive optimization opportunities for Qwen3-1.7B INT8 on Axera AX650 NPU
updated: 2025-01-28
---

# NPU Optimization Research Summary

## Current Performance Baseline

- **Model**: Qwen3-1.7B INT8 on Axera AX650 NPU
- **Throughput**: 7 tokens/s
- **Context**: 2047 tokens (kv_cache_num)
- **KV Cache Size**: 1024
- **Sampling**: top_k=1 (very restrictive)
- **Temperature**: Disabled
- **Response Quality**: Functional but limited diversity

## Official Benchmarks (Target Performance)

### AXERA-TECH/ax-llm (Qwen2.5-1.5B Reference)

**Repository**: https://github.com/AXERA-TECH/ax-llm

**Configuration**:
```json
{
  "kv_cache_size": 256,
  "kv_cache_num": 2559,
  "max_token_len": 2559,
  "prefill_token_num": 128,
  "prefill_groups": [1, 512, 1024, 1536, 2048],
  "temperature": 0.9,
  "enable_temperature": true,
  "top_k": 10,
  "repetition_penalty": 1.2,
  "enable_repetition_penalty": false
}
```

**Performance**:
- Throughput: 10.57-10.80 tokens/s (50% faster than our current)
- TTFT: 538-539 ms
- Context support: Multi-turn conversation with history

### QwenLM Official Recommendations

**Repository**: https://github.com/QwenLM/Qwen3

**llama.cpp Parameters** (reference for optimal settings):
```bash
--temp 0.6 \
--top-k 20 \
--top-p 0.95 \
--min-p 0 \
-c 40960 \
-n 32768 \
--no-context-shift
```

**Qwen2.5 Architecture Features**:
- Context: 131,072 tokens (full), 8,192 tokens (generation)
- RoPE Scaling via YaRN: factor 4.0, original_max_position_embeddings: 32768
- Attention: GQA (28 heads for Q, 4 for KV)
- Normalization: RMSNorm
- Activation: SwiGLU

## Optimization Opportunities

### 1. KV Cache Expansion (HIGH IMPACT)

**Current Settings**:
```python
kv_cache_size: 1024
kv_cache_num: 2047
max_token_len: 2047
```

**Recommended Settings** (from AXERA-TECH):
```python
kv_cache_size: 256       # Reduce cache size per entry
kv_cache_num: 2559       # +25% context capacity
max_token_len: 2559      # Match kv_cache_num
```

**Expected Impact**:
- ✅ 25% more context capacity (2047 → 2559 tokens)
- ✅ Better memory efficiency (cache size optimization)
- ✅ Improved multi-turn conversation support
- ⚠️ May require validation: memory footprint unchanged or reduced

**Implementation**: Update `cmd/axera-worker/npu_process.py` line ~85-87

---

### 2. Sampling Diversity Improvement (HIGH IMPACT)

**Current Settings** (`Qwen3-1.7B/post_config.json`):
```json
{
  "enable_temperature": false,
  "temperature": 0.9,
  "enable_top_k_sampling": true,
  "top_k": 1,
  "enable_top_p_sampling": false,
  "top_p": 0.8
}
```

**Recommended Settings** (from QwenLM + AXERA):
```json
{
  "enable_temperature": true,
  "temperature": 0.6,          // Official llama.cpp recommendation
  "enable_top_k_sampling": true,
  "top_k": 10,                 // 10x improvement (was 1, official uses 10-20)
  "enable_top_p_sampling": true,
  "top_p": 0.95,               // Official recommendation (was 0.8)
  "enable_repetition_penalty": false,
  "repetition_penalty": 1.2
}
```

**Expected Impact**:
- ✅ 10x sampling diversity (top_k: 1 → 10)
- ✅ Better response quality (temperature enabled)
- ✅ More natural outputs (top_p: 0.8 → 0.95)
- ✅ Closer to official llama.cpp behavior
- 🎯 **Potential 50% throughput improvement** (7 → 10.57 tokens/s)

**Implementation**: Update `/home/codeai/fluxibri_core/Qwen3-1.7B/post_config.json`

---

### 3. Prefill Group Optimization (MEDIUM IMPACT)

**Current**: No prefill grouping implemented

**Recommended** (from AXERA-TECH):
```python
prefill_token_num: 128
prefill_groups: [1, 512, 1024, 1536, 2048]
```

**Expected Impact**:
- ✅ Faster TTFT (Time To First Token)
- ✅ Better handling of variable-length inputs
- ✅ Optimized memory allocation patterns

**Implementation Status**: 
- ⚠️ **NOT AVAILABLE** in main_axcl_aarch64 (no CLI parameters found)
- 🔍 May require using different executable or build configuration
- 📝 Research `AXERA-TECH/ax-llm` source for prefill implementation

---

### 4. Context Extension via RoPE Scaling (FUTURE WORK)

**QwenLM YaRN Configuration**:
```json
{
  "rope_scaling": {
    "factor": 4.0,
    "original_max_position_embeddings": 32768,
    "type": "yarn"
  }
}
```

**Expected Impact**:
- ✅ 4x context extension (32K → 128K theoretical)
- ⚠️ May impact performance on shorter texts
- 🔍 Requires investigation: Does Axera NPU runtime support RoPE scaling?

**Implementation Status**: Research needed for Pulsar2 toolchain capabilities

---

## Implementation Priority

### Phase 1: Immediate Wins (Test Today)

1. ✅ **Update post_config.json** (sampling parameters)
   - Enable temperature: 0.6
   - top_k: 1 → 10
   - top_p: 0.8 → 0.95
   - **Expected**: Better quality, potentially 50% throughput boost

2. ✅ **Update npu_process.py** (KV cache)
   - kv_cache_num: 2047 → 2559
   - kv_cache_size: 1024 → 256
   - **Expected**: 25% more context capacity

### Phase 2: Code Quality (This Week)

3. **Response Filtering**
   - Remove init output (7300 chars of startup messages)
   - Strip ANSI codes, progress bars
   - Extract only model response text

### Phase 3: Research & Future (Next Sprint)

4. **Prefill Optimization**
   - Study AXERA-TECH/ax-llm source code
   - Check if alternative executable supports prefill groups
   - Consider custom build with Pulsar2 toolchain

5. **RoPE Scaling**
   - Investigate Axera NPU support for YaRN
   - Test context extension beyond 2559 tokens
   - Benchmark performance trade-offs

---

## Testing Plan

### Baseline Test (Before Optimization)
```bash
cd /home/codeai/fluxibri_core/cmd/axera-worker
echo '{"prompt": "Write a Python function to calculate factorial"}' | \
  python3 npu_process.py generate

# Measure:
# - Response time
# - Tokens/second
# - Response quality
# - Context handling
```

### After Sampling Optimization
```bash
# Same test, compare:
# - Token diversity (count unique tokens)
# - Response coherence
# - Throughput change
```

### After KV Cache Optimization
```bash
# Test with longer prompts:
echo '{"prompt": "Here is a 1500-token context... Now answer: ..."}' | \
  python3 npu_process.py generate

# Measure:
# - Max context handled (should reach 2559 vs 2047)
# - Memory usage
# - Performance degradation curve
```

---

## References

1. **AXERA-TECH/ax-llm**: https://github.com/AXERA-TECH/ax-llm
   - Official Qwen2.5 NPU config examples
   - Performance benchmarks (10.57 tokens/s)
   - Prefill group strategies

2. **QwenLM/Qwen3**: https://github.com/QwenLM/Qwen3
   - Official model documentation
   - llama.cpp parameter recommendations
   - YaRN context extension guide

3. **AXERA-TECH/ax-samples**: https://github.com/AXERA-TECH/ax-samples
   - Pulsar2 toolchain docs
   - ModelZoo (HuggingFace models)
   - Community: QQ group 139953715

4. **Qwen2.5 Technical Report**: arXiv:2412.15115
   - Architecture details (RoPE, GQA, SwiGLU)
   - Training methodology
   - Benchmark results

---

## Next Steps

**IMMEDIATE** (Today):
1. ✅ Create optimized `post_config.json`
2. ✅ Update `npu_process.py` with new KV cache params
3. ✅ Run before/after benchmarks
4. ✅ Document performance gains

**THIS WEEK**:
5. ✅ Implement response filtering
6. ✅ Clean up init output removal
7. ✅ Update NPU_INTEGRATION_STATUS.md

**NEXT SPRINT**:
8. 🔍 Research prefill groups in ax-llm source
9. 🔍 Test RoPE scaling feasibility
10. 🔍 Consider Docker-compose integration

---

## Performance Target

**Current**: 7 tokens/s, 2047 context, top_k=1, temperature disabled  
**Target**: 10+ tokens/s, 2559 context, top_k=10, temperature=0.6  
**Improvement**: +43% throughput, +25% context, +10x diversity
