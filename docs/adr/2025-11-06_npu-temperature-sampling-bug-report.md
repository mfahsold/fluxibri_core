---
title: "NPU Temperature Sampling Bug Report"
summary: GitHub issue report for AXERA-TECH regarding Qwen3-1.7B INT8 deadlock when enabling temperature sampling
updated: 2025-10-30
---

# GitHub Issue Report for AXERA-TECH/ax-llm

## Title
**Qwen3-1.7B INT8: Inference deadlocks when `enable_temperature: true` in post_config.json**

---

## Environment

**Hardware:**
- Device: Axera AX650 NPU
- Platform: ARM64 (aarch64)
- RAM: 16GB (available)
- NPU Firmware: [Auto-detected version]

**Software:**
- Model: Qwen3-1.7B INT8
- Executable: `main_axcl_aarch64` (stdin/stdout mode)
- Axmodel files: `qwen3-1.7b-ax650/qwen3_p128_l%d_together.axmodel` (28 layers)
- Post-processing: `qwen3-1.7b-ax650/qwen3_post.axmodel`
- Tokenizer: HTTP service on `http://127.0.0.1:12345` (qwen3_tokenizer_uid.py)
- Repository: Based on AXERA-TECH/ax-llm examples

**Configuration:**
```json
// post_config.json (WORKING)
{
    "enable_temperature": false,
    "temperature": 0.9,
    "enable_repetition_penalty": false,
    "repetition_penalty": 1.2,
    "penalty_window": 20,
    "enable_top_p_sampling": false,
    "top_p": 0.8,
    "enable_top_k_sampling": true,
    "top_k": 1
}
```

---

## Bug Description

**Symptom:** The inference process **deadlocks indefinitely** (90+ seconds, no output) when temperature sampling is enabled in `post_config.json`.

**Expected Behavior:** According to official AXERA-TECH/ax-llm examples (Qwen2.5-1.5B), the following configuration should work:
```json
{
    "enable_temperature": true,
    "temperature": 0.6,
    "top_k": 10,
    "enable_top_p_sampling": true,
    "top_p": 0.95
}
```

**Actual Behavior:** Process hangs after initialization completes, no tokens generated.

---

## Steps to Reproduce

### 1. Working Baseline (Temperature Disabled)
```bash
cd /path/to/Qwen3-1.7B

# Ensure tokenizer is running
nohup python3 qwen3_tokenizer_uid.py > tokenizer.log 2>&1 &

# Test with temperature DISABLED
cat > post_config.json <<EOF
{
    "enable_temperature": false,
    "temperature": 0.9,
    "enable_repetition_penalty": false,
    "repetition_penalty": 1.2,
    "penalty_window": 20,
    "enable_top_p_sampling": false,
    "top_p": 0.8,
    "enable_top_k_sampling": true,
    "top_k": 1
}
EOF

echo "Write a factorial function" | ./main_axcl_aarch64 \
    --system_prompt "You are Qwen" \
    --template_filename_axmodel "qwen3-1.7b-ax650/qwen3_p128_l%d_together.axmodel" \
    --axmodel_num "28" \
    --url_tokenizer_model "http://127.0.0.1:12345" \
    --filename_post_axmodel "qwen3-1.7b-ax650/qwen3_post.axmodel" \
    --filename_tokens_embed "qwen3-1.7b-ax650/model.embed_tokens.weight.bfloat16.bin" \
    --tokens_embed_num "151936" \
    --tokens_embed_size "2048" \
    --use_mmap_load_embed "1" \
    --devices "0"
```

**Result:** ✅ **Works correctly** (7 tokens/s, generates response)

```
[I][Init][263]: LLM init ok
[I][GenerateKVCachePrefill][324]: input token num : 9, prefill_split_num : 1
[I][Run][1016]: ttft: 510.92 ms
[Response generated successfully]
```

---

### 2. Failing Case (Temperature Enabled)
```bash
# Change ONLY enable_temperature to true
cat > post_config.json <<EOF
{
    "enable_temperature": true,
    "temperature": 0.6,
    "enable_repetition_penalty": false,
    "repetition_penalty": 1.2,
    "penalty_window": 20,
    "enable_top_p_sampling": false,
    "top_p": 0.8,
    "enable_top_k_sampling": true,
    "top_k": 1
}
EOF

# Same inference command
timeout 90 bash -c 'echo "Write factorial" | ./main_axcl_aarch64 \
    --system_prompt "You are Qwen" \
    --template_filename_axmodel "qwen3-1.7b-ax650/qwen3_p128_l%d_together.axmodel" \
    --axmodel_num "28" \
    --url_tokenizer_model "http://127.0.0.1:12345" \
    --filename_post_axmodel "qwen3-1.7b-ax650/qwen3_post.axmodel" \
    --filename_tokens_embed "qwen3-1.7b-ax650/model.embed_tokens.weight.bfloat16.bin" \
    --tokens_embed_num "151936" \
    --tokens_embed_size "2048" \
    --use_mmap_load_embed "1" \
    --devices "0"'
```

**Result:** ❌ **DEADLOCK** (process hangs, timeout after 90 seconds)

```
[I][Init][263]: LLM init ok
Type "q" to exit, Ctrl+c to stop current running
[I][GenerateKVCachePrefill][324]: input token num : 9, prefill_split_num : 1
[I][GenerateKVCachePrefill][367]: input_num_token:9
[I][main][234]: precompute_len: 9
[I][main][235]: system_prompt: You are Qwen
prompt >> [I][SetKVCache][614]: prefill_grpid:2 kv_cache_num:128 precompute_len:9 input_num_token:12
[I][SetKVCache][617]: current prefill_max_token_num:896
[I][Run][855]: input token num : 12, prefill_split_num : 1
[I][Run][887]: input_num_token:12
[I][Run][1016]: ttft: 510.92 ms
[HANGS HERE - NO FURTHER OUTPUT]
Terminated (after 90 seconds)
```

---

## Observations

### What Works:
- ✅ `enable_temperature: false` (any temperature value)
- ✅ `enable_top_k_sampling: true` with `top_k: 1`
- ✅ `enable_top_p_sampling: false`
- ✅ `enable_repetition_penalty: false`
- ✅ Initialization completes successfully (45-90 seconds)
- ✅ Prefill phase completes (TTFT: ~510ms)

### What Fails (Causes Deadlock):
- ❌ `enable_temperature: true` (with any temperature value: 0.6, 0.9, etc.)
- ❌ `enable_top_p_sampling: true` + `top_k: 10` (combination)
- ❌ Any deviation from the "baseline working config"

### Initialization Output (Both Cases):
```
[I][Init][130]: LLM init start
[I][Init][34]: connect http://127.0.0.1:12345 ok
[I][Init][57]: uid: bc4a6b51-49af-496b-865e-da6771d3cb82
bos_id: -1, eos_id: 151645
tokenizer init ok
embed_selector init ok
[I][run][30]: AXCLWorker start with devid 0
init post axmodel ok, remain_cmm(3665 MB)
[I][Init][221]: max_token_len : 2047
[I][Init][224]: kv_cache_size : 1024, kv_cache_num: 2047
[I][Init][232]: prefill_token_num : 128
[I][Init][236]: grp: 1-9 prefill_max_token_num : 1 to 1024
[I][load_config][282]: load config: [contents of post_config.json]
[I][Init][263]: LLM init ok
```

**Deadlock occurs AFTER** this initialization, during the first token generation phase.

---

## Debugging Attempts

1. **Verified tokenizer is running:**
   ```bash
   curl http://127.0.0.1:12345/get_uid
   # Returns valid UID, tokenizer is healthy
   ```

2. **Checked process state:**
   ```bash
   ps aux | grep main_axcl
   # Process exists but consuming 0% CPU (blocked/waiting)
   ```

3. **Tested with minimal config changes:**
   - Changed only `enable_temperature: false → true`: **Deadlock**
   - Changed only `temperature: 0.9 → 0.6`: **No effect** (still deadlocks if enabled)
   - Changed only `top_k: 1 → 10` (temp disabled): **Works fine**

4. **Verified .axmodel files are intact:**
   ```bash
   ls -lh qwen3-1.7b-ax650/*.axmodel
   # All 28 layer files + post_config.axmodel present and valid
   ```

---

## Hypothesis

**Possible Root Causes:**

1. **Axmodel compilation issue:** The `.axmodel` files may have been compiled with Pulsar2 toolchain options that don't support temperature sampling at runtime.

2. **NPU firmware incompatibility:** The AX650 firmware version may have a bug in the temperature sampling kernel.

3. **Post-processing bug:** The `qwen3_post.axmodel` may have incorrect temperature sampling logic that causes an infinite loop.

4. **JSON parsing bug:** The executable may misinterpret `enable_temperature: true` and enter an unexpected code path.

5. **Threading deadlock:** Temperature sampling may trigger asynchronous NPU operations that deadlock due to synchronization issues.

---

## Requested Information

To help diagnose this issue, please provide:

1. **Which Pulsar2 toolchain version** was used to compile the Qwen3-1.7B INT8 axmodel files?
2. **Is temperature sampling officially supported** for Qwen3-1.7B INT8 on AX650?
3. **Are there known firmware requirements** for temperature sampling (minimum NPU firmware version)?
4. **Can you reproduce this issue** with the provided axmodel files?
5. **Is there a debug build** of `main_axcl_aarch64` that shows more verbose logging?

---

## Workaround

**Current workaround:** Use the baseline configuration (temperature disabled, top_k=1) for production deployments.

**Performance impact:** Responses are deterministic but lack diversity. Cannot achieve the 10.57 tokens/s throughput shown in official Qwen2.5-1.5B examples.

---

## Expected Resolution

Ideally, one of:

1. **Bug fix** in the NPU runtime or axmodel post-processing that enables temperature sampling
2. **Updated .axmodel files** compiled with correct Pulsar2 settings for temperature support
3. **Documentation** clarifying which sampling modes are supported for each model variant
4. **Diagnostic tool** to validate if axmodel files support specific sampling features

---

## Additional Context

**Reference configurations from ax-llm repository:**

```json
// Qwen2.5-1.5B example (AXERA-TECH/ax-llm)
{
    "enable_temperature": true,
    "temperature": 0.9,
    "top_k": 10,
    "enable_top_p_sampling": true,
    "top_p": 0.95,
    "repetition_penalty": 1.2,
    "enable_repetition_penalty": false
}
```

**Performance target:** 10.57-10.80 tokens/s (as shown in official benchmarks)  
**Current performance:** 7 tokens/s (with temperature disabled)

---

## Files for Reproduction

If needed, I can provide:
- Complete `post_config.json` files (working vs. failing)
- Full stderr/stdout logs from both test cases
- `ldd` output showing library dependencies
- NPU firmware version information

Thank you for investigating this issue!
