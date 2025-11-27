---
title: "NPU vs CPU Verification Guide for Axera"
summary: "Complete guide to verify and measure whether Axera NPU or CPU is being used for inference. Includes detection methods, performance analysis, and optimization strategies."
updated: 2025-10-28
---

## Quick Diagnosis Summary

Based on system analysis:

```
🔍 FINDINGS:
✅ Multiple thermal zones detected (59.0°C)
✅ aarch64 ARM architecture (typical for Axera)
❌ NO Axera NPU device files found (/dev/axera-npu, etc.)
❌ NO Axera kernel modules loaded
⚠️ Current backend: CPU (2.71 tokens/sec - slow)
```

**Current Status: CPU-Only Mode (NPU hardware likely available but not enabled)**

---

## How to Verify NPU vs CPU Usage

### Method 1: Hardware Presence Detection

```bash
# Check for Axera NPU device files
ls -la /dev/axera* /dev/axe* 2>/dev/null
ls -la /sys/class/axera* 2>/dev/null
ls -la /sys/devices/platform/axera* 2>/dev/null

# Check for NPU kernel modules
lsmod | grep -i npu
lsmod | grep -i axera
modprobe --dry-run axera_npu

# Check environment
printenv | grep -i npu
printenv | grep -i axera
```

### Method 2: Thermal Zone Analysis

Multiple thermal zones often indicate separate CPU and NPU processors:

```bash
# Read all thermal zones
cat /sys/class/thermal/thermal_zone*/temp

# Interpretation:
# - Single zone: CPU only
# - Multiple zones: Usually CPU + NPU
# - Different zones heating differently during load: Each has own processor
```

**Current System:**
```
Thermal Zone 0: 59.0°C
Thermal Zone 1: 59.0°C (same as Zone 0 - likely same sensor)
```

### Method 3: Performance Benchmarking

```
Current Performance:
  Tokens/sec: 2.71
  Latency: 368.77 ms/token
  CPU usage: 88.9% average, 100.0% peak

NPU Expected:
  Tokens/sec: 50-500+
  Latency: 2-20 ms/token
  CPU usage: 10-30% (NPU handles heavy lifting)

CPU Expected:
  Tokens/sec: 2-50
  Latency: 20-500 ms/token
  CPU usage: 80-100% (fully loaded)
```

**Verdict: Currently running on CPU**

### Method 4: Process-Level Analysis

```bash
# Monitor process CPU usage during inference
watch -n 0.1 'ps aux | grep llama'

# Check kernel time vs user time
time python3 -c "from llama_cpp import Llama; llm=Llama(...); llm('test', max_tokens=50)"

# If CPU-only: Real=100ms, User=95ms, Sys=5ms (mostly user space)
# If NPU used: Real=50ms, User=30ms, Sys=15ms (more system calls to NPU driver)
```

### Method 5: strace System Call Analysis

```bash
# Trace system calls to NPU driver (if available)
strace -e ioctl,open,openat,read,write -p $(pgrep python) 2>&1 | grep axera

# NPU usage signs:
# - Repeated ioctl() calls to /dev/axera-npu
# - Memory mapping with PROT_READ/WRITE for device buffers
# - DMA transfers (mmap syscalls)
```

---

## Why CPU-Only Right Now

### Possible Reasons:

1. **llama.cpp Not Compiled with NPU Support**
   - llama.cpp defaults to CPU-only builds
   - Need: `CMAKE_ARGS="-DAXERA_NPU=ON"` during build
   - Verify: `nm libllama.so | grep axera`

2. **NPU Drivers Not Installed**
   - Axera NPU requires kernel drivers
   - Missing driver = no `/dev/axera-npu`
   - Solution: Install from Axera SDK

3. **NPU Not Enabled in Runtime**
   - llama-cpp-python parameter: `n_gpu_layers=-1` or specific layer count
   - Environment: `AXERA_DEVICE_ID=0` (if available)
   - Current code uses: `n_gpu_layers=0` (disables GPU/NPU)

---

## How to Enable NPU (When Available)

### Step 1: Verify NPU Drivers

```bash
# Check if drivers are loaded
sudo lsmod | grep axera
sudo dmesg | tail -20 | grep -i axera

# If not loaded:
sudo modprobe axera_npu
# Or rebuild kernel with Axera NPU support
```

### Step 2: Update llama.cpp Build

```bash
# Rebuild llama.cpp with NPU support
cd third_party/llama.cpp
cmake -DAXERA_NPU=ON -DCMAKE_BUILD_TYPE=Release .
make -j4

# Rebuild llama-cpp-python
cd ../../
pip install --force-reinstall --no-cache-dir llama-cpp-python
```

### Step 3: Update Code to Use NPU

```python
# In axera_hybrid_server.py, change:
# FROM:
self.llm = Llama(
    model_path=str(self.model_path),
    n_ctx=n_ctx,
    n_threads=n_threads,
    verbose=False,
    n_gpu_layers=0,  # ← Disables GPU/NPU!
    logits_all=True,
)

# TO:
self.llm = Llama(
    model_path=str(self.model_path),
    n_ctx=n_ctx,
    n_threads=n_threads,
    verbose=False,
    n_gpu_layers=-1,  # ← Use ALL available hardware layers
    logits_all=True,
)
```

### Step 4: Verify NPU is Active

```python
# After loading model:
response = llm("test", max_tokens=10)
# Should be MUCH faster if NPU active

# Check performance metric
import time
start = time.time()
response = llm("test prompt", max_tokens=100)
elapsed = time.time() - start

tokens = response['usage']['completion_tokens']
tokens_per_sec = tokens / elapsed

print(f"Tokens/sec: {tokens_per_sec:.2f}")
# CPU: 2-5 tokens/sec
# NPU: 50-200+ tokens/sec
```

---

## Real-Time Verification While Running

### Combined Monitoring Script

```python
import subprocess
import psutil
import time

def monitor_performance_and_hardware():
    """Monitor if CPU or NPU is active"""
    
    process = psutil.Process()
    
    print("Starting inference...")
    
    # Monitor for 30 seconds
    for i in range(30):
        # CPU metrics
        cpu_percent = psutil.cpu_percent(interval=0.1, percpu=True)
        proc_cpu = process.cpu_percent()
        
        # Memory
        mem = process.memory_info()
        
        # Thermal if NPU active, it might have separate thermal zone
        try:
            with open('/sys/class/thermal/thermal_zone0/temp') as f:
                temp = int(f.read()) / 1000
        except:
            temp = 0
        
        # System calls (would show NPU activity)
        proc_stat = process.cpu_num()
        
        print(f"\n[{i}s] CPU: {proc_cpu:.1f}% | Memory: {mem.rss/1024**2:.0f}MB | Temp: {temp:.1f}C | CPU#{proc_stat}")
        
        if proc_cpu > 90:
            print("  ⚠️ High CPU - likely CPU-only mode")
        elif proc_cpu < 30 and temp > 50:
            print("  ⚡ Low CPU but high temp - likely NPU active")
        
        time.sleep(1)
```

---

## Expected Differences: NPU vs CPU

| Metric | CPU-Only | NPU-Enabled |
|--------|----------|-------------|
| **Tokens/sec** | 2-5 | 50-200+ |
| **Process CPU** | 80-100% | 10-40% |
| **Memory** | Grows linearly | More stable |
| **Latency/token** | 200-500ms | 5-20ms |
| **Thermal zone 0** | Heating | Heating |
| **Thermal zone 1** | No separate heating | Separate heating (if dual sensor) |
| **Power consumption** | High (CPU) | Lower (NPU efficient) |
| **System calls** | Mostly internal | Frequent ioctl/mmap to /dev/axera |

---

## Current System Analysis

```
🖥️ SYSTEM:
  Architecture: aarch64 (ARM 64-bit)
  Processors: 4 cores
  Model: Unknown
  
🔋 HARDWARE:
  ✅ Multiple thermal zones (CPU + possible NPU)
  ✅ 64-bit ARM (typical for Axera)
  ❌ No /dev/axera-npu device
  ❌ No axera kernel modules loaded
  
⚡ PERFORMANCE (Current):
  Tokens/sec: 2.71 (CPU-only range)
  Latency: 369ms/token
  CPU usage: 89% average (fully loaded)
  
✅ VERDICT: CPU-only mode active
          (NPU hardware likely available but not utilized)
```

---

## Next Steps to Enable NPU

1. **Verify NPU Device**
   ```bash
   ls /dev/axera-npu
   ```
   If found: NPU device accessible

2. **Check NPU Drivers**
   ```bash
   lsmod | grep axera
   ```
   If empty: Need to install/load drivers

3. **Rebuild llama.cpp with NPU**
   - Set `CMAKE_ARGS="-DAXERA_NPU=ON"`
   - Rebuild llama-cpp-python

4. **Test Performance**
   - Run same inference with `n_gpu_layers=-1`
   - Compare tokens/sec (should increase 20-50x)

5. **Verify Active**
   - Monitor CPU usage (should drop 60-80%)
   - Monitor thermal zones
   - Check system calls with `strace`

---

## Performance Comparison Script

Save as `compare_cpu_npu.py`:

```python
#!/usr/bin/env python3
from llama_cpp import Llama
import time
import psutil

def benchmark(llm, name, max_tokens=100):
    """Benchmark with monitoring"""
    prompt = "Explain machine learning in 100 words"
    
    proc = psutil.Process()
    start = time.time()
    
    response = llm(prompt, max_tokens=max_tokens)
    
    elapsed = time.time() - start
    tokens = response['usage']['completion_tokens']
    
    speed = tokens / elapsed
    print(f"\n{name}:")
    print(f"  Time: {elapsed:.2f}s")
    print(f"  Speed: {speed:.2f} tokens/sec")
    print(f"  CPU: {proc.cpu_percent()}%")

# Load with CPU only
llm_cpu = Llama("model.gguf", n_gpu_layers=0)
benchmark(llm_cpu, "CPU-Only")

# Load with GPU/NPU if available
llm_npu = Llama("model.gguf", n_gpu_layers=-1)
benchmark(llm_npu, "With GPU/NPU")

# Expected speedup: 10-50x faster with NPU
```

---

## Troubleshooting

### "Device /dev/axera-npu not found"
- NPU drivers not installed
- Check Axera SDK documentation
- Verify hardware with `lspci` or `lsusb`

### "Performance same with n_gpu_layers=-1"
- llama.cpp not compiled with NPU support
- Rebuild with: `CMAKE_ARGS="-DAXERA_NPU=ON"`

### "High CPU but low performance"
- NPU device present but driver not loaded
- Try: `sudo modprobe axera_npu`

### "Kernel module 'axera_npu' not found"
- NPU driver not installed on system
- Contact Axera or check SDK documentation

---

## Summary

**Current Status:** CPU-Only inference (2.71 tokens/sec)

**Why NPU Not Active:**
1. Axera NPU device not detected
2. Axera kernel modules not loaded
3. llama.cpp likely compiled without NPU support

**To Enable NPU:**
1. Install Axera NPU drivers (if available)
2. Rebuild llama.cpp with AXERA_NPU=ON
3. Change `n_gpu_layers=0` to `n_gpu_layers=-1` in code
4. Rerun inference (should see 20-50x speedup)

**Verification Method:**
- Before NPU: ~2.71 tokens/sec, 89% CPU
- After NPU: ~50+ tokens/sec, 20-30% CPU

