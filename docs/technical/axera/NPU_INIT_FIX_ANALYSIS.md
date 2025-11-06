---
title: "NPU Initialization Fix - Missing AX_SYS_Init()"
summary: "Analysis of error 127 and the missing system initialization step"
updated: 2025-10-28
---

## NPU Initialization Issue - Root Cause Analysis

### Problem
- **Error Code**: 127 (returned by `AX_ENGINE_Init()`)
- **Impact**: NPU initialization fails, CPU fallback is used
- **Root Cause**: **Missing `AX_SYS_Init()` call before `AX_ENGINE_Init()`**

### Error Code 127 Analysis

Error code 127 in Linux/C typically means:
- "Command not found" in shell scripts
- **Invalid/unavailable library function in this context**
- The NPU system wasn't initialized, so the ENGINE API can't function

### Solution

The correct initialization sequence MUST be:

```cpp
// Step 1: Initialize Axera System (REQUIRED!)
AX_SYS_Init();

// Step 2: Initialize Axera Engine (NPU)
AX_ENGINE_NPU_ATTR_T attr;
memset(&attr, 0, sizeof(attr));
attr.eHardMode = AX_ENGINE_VIRTUAL_NPU_DISABLE;

AX_S32 ret = AX_ENGINE_Init(&attr);
if (ret == 0) {
    // Success!
} else {
    // Failed
}

// ... do work ...

// Cleanup (reverse order)
AX_ENGINE_Deinit();
AX_SYS_Deinit();
```

### Key Points

1. **AX_SYS_Init()** initializes:
   - Memory pools
   - Device drivers
   - Kernel modules
   - Inter-processor communication
   - Global system state

2. **Without AX_SYS_Init()**: The NPU hardware/drivers aren't ready, so ENGINE_Init returns error 127

3. **AX_SYS_Deinit()** MUST be called to clean up (reverse order of init)

### Current Code Issue

**File**: `cmd/axera_gguf_inference.py`

Current C++ wrapper code:
```cpp
AX_ENGINE_NPU_ATTR_T attr;
memset(&attr, 0, sizeof(attr));
attr.eHardMode = AX_ENGINE_VIRTUAL_NPU_DISABLE;

AX_S32 ret = AX_ENGINE_Init(&attr);  // ❌ FAILS - no AX_SYS_Init() first!
```

### Fix Required

Add `AX_SYS_Init()` before `AX_ENGINE_Init()` in the C++ wrapper code.

### API Headers

- **Located**: `/home/codeai/ax-llm/build/msp_3.6.2/out/include/`
- **Engine API**: `ax_engine_api.h`
- **System API**: Need to find `ax_sys_api.h` or similar

### Next Steps

1. Find the correct header file for `AX_SYS_Init()`
2. Update the C++ wrapper to call `AX_SYS_Init()` before `AX_ENGINE_Init()`
3. Update the C++ wrapper to call `AX_SYS_Deinit()` after `AX_ENGINE_Deinit()`
4. Test NPU initialization
5. Verify llama.cpp integration works with NPU

---

**Discovery Date**: 2025-10-28  
**Status**: Fix in progress
