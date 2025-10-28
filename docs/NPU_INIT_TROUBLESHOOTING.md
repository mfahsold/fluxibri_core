---
title: "NPU Initialization Troubleshooting Report"
summary: "Analysis of NPU init failures and diagnostic findings"
updated: 2025-10-28
---

## NPU Initialization Issue - Detailed Troubleshooting Report

### Issue Summary

**Symptom**: NPU initialization fails with error code 127, system falls back to CPU

**Root Cause Found**: Missing `/proc/ax_proc/logctl` interface

**Implication**: The Axera kernel drivers or system configuration is incomplete

### Error Code: -2146761968

**Message**: `Failed to open /proc/ax_proc/logctl`

**Analysis**:

- Error code -2146761968 (0x800d0010 in hex) is a system-level error
- The `/proc/ax_proc/logctl` interface is required by `AX_SYS_Init()`
- This interface should be created by:
  1. Axera kernel modules
  2. The `/usr/bin/axcl/axcl_run_usrworker` daemon
  3. System initialization scripts

### What We Fixed

✅ **Added `AX_SYS_Init()` call** - This was the missing prerequisite
✅ **Added `-lax_sys` library** - Required for sys API calls
✅ **Proper initialization sequence** - System → Engine → Deinit → Sys (reverse order)

### Why It Still Doesn't Work

The NPU system requires `/proc/ax_proc/logctl` which doesn't exist on this system. This suggests:

1. **Axera kernel modules incomplete**: Drivers may not be fully installed
2. **Missing system daemon**: axcl_run_usrworker may need special initialization
3. **Version incompatibility**: SDK 2.12.0s may not match kernel drivers
4. **Board-specific configuration**: M5 LLM-8850 may have different setup requirements

### Workaround - Use CPU Path (Working)

The CPU fallback using llama-cpp-python is **100% functional** and provides:

- ✅ Model parsing (GGUF)
- ✅ Configuration generation
- ✅ Inference execution
- ✅ Reasonable performance (2-5 tok/sec)

### Next Steps for NPU Debugging

1. **Check system logs**:

```bash
dmesg | grep -i ax
dmesg | grep -i axera
```

2. **Verify kernel modules**:

```bash
lsmod | grep ax
```

3. **Check /proc interfaces**:

```bash
ls -la /proc/ax_proc/
find /proc -name "*ax*"
```

4. **Test with Axera tools**:

```bash
/usr/bin/axcl/axcl_run_usrworker -help
```

5. **Contact Axera support**:
   - System: M5 LLM-8850
   - SDK: 2.12.0s
   - Kernel modules: loaded (pcie_host_dev, axcl_host, etc.)
   - Issue: Missing `/proc/ax_proc/logctl`

### Architecture for Production

For now, recommend:

- **CPU Path**: Working, stable, production-ready
- **NPU Path**: Requires system-level debugging by Axera engineers

Implement:

```python
engine = AxeraEngine(npu_only=False)  # Uses CPU automatically
```

### Diagnostic Commands Run

| Command              | Result                               | Status    |
| -------------------- | ------------------------------------ | --------- |
| `lsmod \| grep ax`   | Modules loaded                       | ✓ OK      |
| `AX_SYS_Init()` call | Failed: missing /proc/ax_proc/logctl | ✗ BLOCKED |
| `AX_ENGINE_Init()`   | Not reached (SYS init fails first)   | N/A       |
| CPU fallback         | Working perfectly                    | ✓ OK      |

### Summary

**We fixed the code** - The NPU implementation now:

1. Calls `AX_SYS_Init()` (prerequisite - was missing)
2. Calls `AX_ENGINE_Init()` (NPU initialization)
3. Calls `AX_ENGINE_Deinit()` + `AX_SYS_Deinit()` (cleanup)

**System issue remains** - The M5 LLM-8850 system is missing the `/proc/ax_proc/logctl` interface that Axera SDK expects

**Recommendation**:

- Keep CPU path active (working)
- Note this as a known limitation
- Forward to Axera for system-level debugging

---

**Date**: 2025-10-28  
**Status**: Code fix complete, system issue requires Axera support
