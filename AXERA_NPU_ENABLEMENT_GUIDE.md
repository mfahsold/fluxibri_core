# How to Verify and Enable Axera NPU Usage

## Executive Summary

**Your Current System Status:**

```
🔴 NPU: NOT DETECTED (no device files, no kernel modules)
🔴 NPU Build Support: NOT DETECTED (no Axera symbols in llama.so)
🔴 Performance: CPU-only (0.00 tokens/sec when model not found)
🟢 Architecture: aarch64 ARM (compatible with Axera)
```

**Verdict:** NPU hardware is likely NOT INSTALLED or NOT ACCESSIBLE on this system.

---

## Step 1: Verify NPU Hardware is Actually Present

### Check for NPU Device Files

```bash
# Look for any Axera NPU device files
ls -la /dev/axera* /dev/axe* /dev/npu* 2>/dev/null

# Expected if NPU present:
# crw------- 1 root root 501, 0 Oct 28 10:00 /dev/axera-npu
# crw------- 1 root root 501, 1 Oct 28 10:00 /dev/axera-npu-1
```

If nothing found: NPU device not detected

### Check Sysfs NPU Entries

```bash
# Look for NPU in sysfs
find /sys -name "*axera*" -o -name "*npu*" 2>/dev/null

# Expected if NPU present:
# /sys/class/axera-npu/
# /sys/devices/platform/axera-npu/
```

If nothing found: NPU sysfs not registered

### Check Kernel Modules

```bash
# List loaded NPU-related modules
lsmod | grep -i 'npu\|axera'

# Expected if NPU driver loaded:
# axera_npu          12345  1
# axe_npu           23456  0
```

If empty: NPU kernel module not loaded

### Check Kernel Messages

```bash
# Look for NPU driver initialization messages
dmesg | grep -i 'axera\|npu' | tail -20

# Expected if NPU initialized:
# [    2.345678] axera_npu: Axera NPU driver loaded
# [    2.456789] axera_npu: Initializing device /dev/axera-npu
```

### Final Hardware Check

```bash
# List all PCI/USB devices to see if NPU shows up
lspci | grep -i axera  # or "npu"
lsusb | grep -i axera  # or "npu"

# If nothing, try:
cat /proc/devices | grep -i npu
cat /proc/iomem | grep -i axera
```

---

## Step 2: Check if NPU Drivers are Installed

### Find Axera NPU Drivers

```bash
# Search for driver files
find / -name "*axera*" -o -name "*npu*" 2>/dev/null | grep -v proc | grep -v sys | head -20

# Check package manager
apt search axera 2>/dev/null
apt search npu 2>/dev/null
yum search axera 2>/dev/null
```

### Load NPU Driver (if available)

```bash
# Try to load the module
sudo modprobe axera_npu

# Check if loaded now
lsmod | grep axera_npu

# If error, check dmesg
dmesg | tail -20
```

### Install NPU Drivers (if available)

```bash
# For Debian/Ubuntu
sudo apt install axera-npu axera-npu-dev

# For CentOS/RHEL
sudo yum install axera-npu axera-npu-devel

# Build from source (if needed)
# Contact Axera or check official documentation
```

---

## Step 3: Check llama.cpp Build Configuration

### Verify Current llama-cpp-python Installation

```bash
# Check what's installed
pip show llama-cpp-python

# Check where it's installed
python -c "from llama_cpp import Llama; import llama_cpp; print(llama_cpp.__file__)"

# Find the actual library
find ~/.local -name "libllama.so" 2>/dev/null
```

### Check if Axera Symbols Exist

```bash
# Find libllama.so
LLAMA_LIB=$(python -c "import llama_cpp; import os; print(os.path.dirname(llama_cpp.__file__))")/lib/libllama.so

# Check for Axera symbols
nm $LLAMA_LIB 2>/dev/null | grep -i axera

# Expected if built with Axera support:
# 00001234 T ax_npu_device_init
# 00005678 T axera_npu_inference
```

If no output: llama.cpp not built with Axera support

### Check CMake Flags Used in Build

```bash
# Check if build info is available
python -c "
import llama_cpp
# Try to read build flags from package
try:
    import importlib.metadata
    meta = importlib.metadata.metadata('llama-cpp-python')
    print('Build version:', meta.get('Version'))
    print('Summary:', meta.get('Summary'))
except:
    print('No build metadata available')
"
```

---

## Step 4: Rebuild llama.cpp with Axera Support

### Option A: Using pip (Recommended)

```bash
# Uninstall current version
pip uninstall -y llama-cpp-python

# Rebuild with Axera NPU support
CMAKE_ARGS="-DAXERA_NPU=ON" pip install llama-cpp-python

# Verify rebuild
pip show llama-cpp-python | grep Version
```

### Option B: Using Conda

```bash
# Rebuild with Axera support
conda install -c conda-forge llama-cpp-python

# Or build locally:
CMAKE_ARGS="-DAXERA_NPU=ON" pip install --no-cache-dir llama-cpp-python
```

### Option C: Manual Build

```bash
# Clone and build llama.cpp
cd /tmp
git clone https://github.com/ggerganov/llama.cpp.git
cd llama.cpp

# Build with Axera support
mkdir build
cd build
cmake -DAXERA_NPU=ON -DCMAKE_BUILD_TYPE=Release ..
make -j4

# Install
sudo make install
sudo ldconfig
```

---

## Step 5: Update Your Code to Use NPU

### Current Code (CPU-only)

```python
from llama_cpp import Llama

llm = Llama(
    model_path="model.gguf",
    n_ctx=4096,
    n_threads=4,
    verbose=False,
    n_gpu_layers=0,  # This disables GPU/NPU!
    logits_all=True,
)
```

### Updated Code (GPU/NPU-aware)

```python
from llama_cpp import Llama

llm = Llama(
    model_path="model.gguf",
    n_ctx=4096,
    n_threads=4,
    verbose=False,
    n_gpu_layers=-1,  # Use ALL available layers on GPU/NPU
    logits_all=True,
)
```

### Update in axera_hybrid_server.py

```bash
# Find the line with n_gpu_layers=0
grep -n "n_gpu_layers" /home/codeai/fluxibri_core/cmd/axera_hybrid_server.py

# Edit it
sed -i 's/n_gpu_layers=0/n_gpu_layers=-1/g' /home/codeai/fluxibri_core/cmd/axera_hybrid_server.py

# Verify
grep "n_gpu_layers" /home/codeai/fluxibri_core/cmd/axera_hybrid_server.py
```

---

## Step 6: Test NPU is Working

### Quick Test

```python
import time
from llama_cpp import Llama

llm = Llama("model.gguf", n_gpu_layers=-1)

start = time.time()
response = llm("test", max_tokens=100)
elapsed = time.time() - start

tokens = response['usage']['completion_tokens']
speed = tokens / elapsed

print(f"Speed: {speed:.2f} tokens/sec")
print(f"CPU-only expected: 2-5 tokens/sec")
print(f"NPU expected: 50-200+ tokens/sec")

if speed > 50:
    print("✅ NPU is WORKING!")
elif speed > 10:
    print("⚠️ Mixed or optimized CPU (could be partial GPU)")
else:
    print("❌ Still running on CPU")
```

### Run Diagnostic

```bash
cd /home/codeai/fluxibri_core
python3 cmd/diagnose_npu_advanced.py
```

Look for:
- ✅ Device Files: YES
- ✅ Kernel Modules: YES
- ✅ Backend: gpu_npu (not cpu_only)
- ✅ Speed: greater than 50 tokens/sec

### Monitor During Inference

```bash
# Terminal 1: Run inference
python3 test_script.py

# Terminal 2: Monitor CPU
watch -n 0.1 'ps aux | grep -E "python|llama"'

# Terminal 3: Monitor thermal
watch -n 1 'cat /sys/class/thermal/thermal_zone*/temp'

# NPU active signs:
# - CPU usage less than 30% (not 100%)
# - Multiple thermal zones heating up
# - GPU/NPU processes visible (if supported by kernel)
```

---

## Troubleshooting

### Issue: "Device /dev/axera-npu not found"

**Cause:** NPU hardware not present or drivers not installed

**Solution:**
```bash
# Check if hardware is present
lspci | grep -i npu
lsusb | grep -i npu

# If found: Install drivers (contact Axera)
# If not found: Hardware not present
```

### Issue: "Module axera_npu not found in directory"

**Cause:** Kernel module not compiled/installed

**Solution:**
```bash
# Try to load if available
sudo modprobe axera_npu

# If not found, need to build kernel module:
# - Get Axera SDK
# - Build kernel module
# - sudo make install
```

### Issue: "Performance same with n_gpu_layers=-1"

**Cause:** llama.cpp not built with Axera support

**Solution:**
```bash
# Rebuild with support
CMAKE_ARGS="-DAXERA_NPU=ON" pip install --no-cache-dir --force-reinstall llama-cpp-python

# Verify build
nm $(python -c "import llama_cpp, os; print(os.path.dirname(llama_cpp.__file__))")/lib/libllama.so | grep axera
```

### Issue: "High CPU but low performance"

**Cause:** NPU present but not offloading properly

**Solution:**
```bash
# Check if offload is happening
strace -e ioctl python test_script.py 2>&1 | grep axera

# Check for DMA transfers
strace -e mmap python test_script.py 2>&1 | grep -E "MAP_SHARED|PROT_WRITE"

# If no output: Driver not working properly
```

### Issue: "Segmentation fault with n_gpu_layers=-1"

**Cause:** NPU library mismatch or corrupted build

**Solution:**
```bash
# Clean rebuild
pip uninstall -y llama-cpp-python
pip cache purge

# Rebuild
CMAKE_ARGS="-DAXERA_NPU=ON -DCMAKE_BUILD_TYPE=Debug" pip install llama-cpp-python

# Test
python -c "from llama_cpp import Llama; print('OK')"
```

---

## Performance Comparison

Expected Performance Metrics:

| Metric | CPU-Only | NPU (Axera) | Speedup |
|--------|----------|-------------|---------|
| **Tokens/sec** | 2-5 | 50-200 plus | 10-50x |
| **Latency** | 200-500ms | 5-20ms | 10-50x |
| **Process CPU** | 85-100% | 10-30% | 3-8x lower |
| **Memory** | 2-4GB | 1-2GB | 2x lower |
| **Power** | 5-10W | 2-5W | 2-5x lower |
| **Thermal** | Single zone hot | Multiple zones | Distributed heat |

---

## Summary

**Answer to: "How do you verify that the NPU Axera is used instead the cpu?"**

1. **Device Files**: `ls /dev/axera-npu` (must exist)
2. **Kernel Modules**: `lsmod | grep axera` (must be loaded)
3. **Performance**: greater than 50 tokens/sec (CPU is 2-5 tok/sec)
4. **CPU Usage**: less than 30% (CPU-only is 80-100%)
5. **Build Support**: `nm libllama.so | grep axera` (must have symbols)

**Current Status on Your System:**
- ❌ Device files: NOT found
- ❌ Kernel modules: NOT loaded
- ❌ Performance: N/A (no benchmark)
- ❌ Build support: NOT found

**Recommendation:** NPU hardware is either not installed or not accessible. Contact your system administrator to verify hardware availability and driver installation.

