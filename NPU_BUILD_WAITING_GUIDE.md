---
title: "Axera NPU Build - Waiting Guide"
summary: "What to do while llama-cpp-python is building with NPU support"
updated: 2025-10-28
---

# ⏳ Axera NPU Build - Waiting Guide

## Current Status (as of 01:51 UTC)

```
✅ Build Process ID: 270435
✅ Elapsed Time: 3+ minutes
✅ Current Phase: Installing build dependencies
✅ Expected Total Duration: 15-20 minutes
```

**Download Progress:**
- llama-cpp-python 0.3.16: ✅ **COMPLETED** (50.7 MB, 2.0 MB/s)
- Build dependencies: 🟡 **IN PROGRESS**
- Source code compilation: ⏳ **PENDING** (will take 10-15 minutes)

---

## What's Happening Now

The build process is fetching and setting up:

1. **Build Dependencies** (numpy, scikit-build-core, etc.)
   - Installing setuptools plugins
   - Resolving C++ compiler flags
   - Checking Axera SDK availability

2. **Upcoming: C++ Compilation**
   - CMake will generate build files with `-DAXERA_NPU=ON`
   - Ninja will compile llama.cpp with Axera backend
   - This is where CPU usage will spike to 100%

3. **Final: Python Packaging**
   - Wrapping compiled library as Python module
   - Installing to venv: `~/.local/lib/python3.13/site-packages/`

---

## 📊 How to Monitor Build Progress

### Option 1: Watch Log File (RECOMMENDED)
```bash
# In a separate terminal:
watch -n 2 'tail -20 /tmp/axera_build.log'
```

Expected progression:
```
Collecting llama-cpp-python      ← Phase 1 (DONE)
Downloading llama_cpp_python     ← Phase 1 (DONE)
Installing build dependencies    ← Phase 2 (NOW)
Preparing metadata               ← Phase 2 (SOON)
Installing collected packages    ← Phase 3 (LATER)
Running setup.py build_ext       ← Phase 4 (COMPILATION - CPU spikes 100%)
Successfully installed           ← Phase 5 (SUCCESS)
```

### Option 2: Process Monitor
```bash
# In a separate terminal - shows CPU/Memory usage:
watch -n 1 'ps -p 270435 -o pid,cmd,%cpu,%mem,etime,cputime'
```

Expected:
- Phase 1-2: 0% CPU (downloading/resolving)
- Phase 3-4: 100% CPU (compilation) ← **This will happen soon**
- Phase 5: 0% CPU (wrapping)

### Option 3: System Load
```bash
# Quick check of system load during compilation
watch -n 1 'echo "CPU Load:" && uptime && echo "" && echo "Memory:" && free -h'
```

---

## ✅ What You Can Do While Waiting

### Option A: Prepare Test Infrastructure (5 min)
```bash
# Review test script that will run after build:
cat test_axera_npu.py

# Or: Check build verification script:
cat VERIFY_NPU_BUILD.sh
```

### Option B: Review Documentation (10 min)
```bash
# Read about NPU acceleration patterns:
cat cmd/axera_hybrid_server.py | grep -A 10 "n_gpu_layers"

# Or: Check Axera SDK documentation:
ls /usr/include/axcl/ | head -20
```

### Option C: Prepare Test Command (2 min)
```bash
# Pre-stage the test command you'll run after build:
source axera_venv/bin/activate
# (don't run yet - wait for build to complete)
python3 -c "import llama_cpp; print('Ready to test!')"
```

### Option D: Do Something Else (30+ min)
The build will run in the background. You can:
- Work on other tasks
- Check emails
- Have a coffee ☕
- Read documentation

**The build will complete automatically.** Come back in 15-20 minutes.

---

## 🚨 Signs Something Went Wrong

### ❌ No Progress (CPU at 0% for >5 minutes in middle phase)
```bash
# Check if process is hanging:
ps -p 270435
tail -50 /tmp/axera_build.log | grep -i error
```

**Fix**: Kill and restart
```bash
kill 270435
source axera_venv/bin/activate
CMAKE_ARGS="-DAXERA_NPU=ON -DCMAKE_BUILD_TYPE=Release" \
  pip install llama-cpp-python --no-binary llama-cpp-python
```

### ❌ Build Failed (Error message in log)
```bash
# Check specific error:
grep -i "error\|failed\|fatal" /tmp/axera_build.log | tail -10
```

**Common fixes**:
- Missing build tools: `pip install --upgrade pip setuptools wheel`
- Axera SDK not found: `ls /usr/include/axcl/`
- Disk space: `df -h` (need >500MB free)

### ❌ Process Disappeared
```bash
# May have completed successfully:
ps -p 270435  # No output = completed
echo $?       # 0 = success, else = error

# Check if installed:
~/.local/lib/python3.13/site-packages/llama_cpp/
```

---

## ✅ How to Verify Build Success

### Automatic Verification (when build completes)
```bash
bash VERIFY_NPU_BUILD.sh
```

This script will check:
- ✅ llama-cpp-python installed
- ✅ Axera symbols in libllama.so
- ✅ Axera runtime libraries available
- ✅ Hardware ready
- ✅ Test infrastructure ready

### Manual Verification
```bash
source axera_venv/bin/activate

# 1. Import test
python3 -c "from llama_cpp import Llama; print('✅ Import successful')"

# 2. Check for Axera support
python3 -c "import llama_cpp; print(llama_cpp.__version__)"

# 3. Check library for Axera symbols
nm ~/.local/lib/python3.13/site-packages/llama_cpp/libllama.so | grep -i axera
```

---

## 📋 Timeline

| Time  | Status       | Action                                      |
| ----- | ------------ | ------------------------------------------- |
| 01:47 | Download     | llama-cpp-python fetching                   |
| 01:51 | Dependencies | Build tools installing                      |
| 02:00 | Compilation  | **CPU will spike to 100%** (WATCH FOR THIS) |
| 02:15 | Packaging    | Creating Python module                      |
| 02:30 | Complete     | Ready for testing                           |

---

## 🔔 What to Do When Build Completes

### Immediate (as soon as build finishes)
```bash
# Run verification
bash VERIFY_NPU_BUILD.sh

# This will show:
# ✅ Build status
# ✅ Axera support detected
# ✅ Hardware status
# ✅ Next steps
```

### Then (within 5 minutes)
```bash
# Run performance test
source axera_venv/bin/activate
python3 test_axera_npu.py

# Monitor hardware during test (in separate terminal)
watch -n 1 'axcl-smi'
```

### Expected Results
- **Tokens/sec**: 50-200+ (was 2-5 before)
- **CPU usage**: 10-30% (was 85-100% before)
- **NPU memory**: Growing (was 0% before)
- **Response**: 5-20ms per token (was 200-500ms before)

If you see these numbers:
```
✅ NPU ACCELERATION IS WORKING!
```

---

## 🎯 Summary

| What            | Time          | Action                                |
| --------------- | ------------- | ------------------------------------- |
| **Now**         | 3 min elapsed | Build dependencies installing         |
| **Next 5 min**  | 8 min total   | Compilation starting (CPU will spike) |
| **Next 10 min** | 15 min total  | Heavy compilation (multicore build)   |
| **Final 5 min** | 20 min total  | Wrapping & installation               |
| **When done**   | N/A           | Run `bash VERIFY_NPU_BUILD.sh`        |

**You're doing great! The NPU activation is almost complete.** 🚀

Come back in 15-20 minutes or when you see CPU spike to 100%.
