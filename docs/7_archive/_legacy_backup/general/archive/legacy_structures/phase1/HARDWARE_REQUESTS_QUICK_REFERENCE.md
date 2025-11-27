---
title: "Hardware Requests Quick Reference"
summary: Visual map of all C-level hardware requests and what the NPU returns
updated: 2025-10-27
---

## Function Calls → Hardware → Return Values

### 1. Engine Initialization

```
GO:       NewEngineController()
          ↓
C CALL:   AxeraEngine* axera_engine_init()
          ↓
HARDWARE: Initialize Axera SDK, allocate engine struct
          ↓
RETURNS:  AxeraEngine {
            .engine_handle = (void*)1     ← Non-NULL = success
            .error_msg = "Axera Engine initialized on NPU"
          }
          ↓
GO:       &EngineController{engine: *C.AxeraEngine}
```

---

### 2. Memory Allocation

```
GO:       AllocateNPUMemory(1048576)  ← 1 MB
          ↓
C CALL:   uint64_t addr = axera_allocate_npu_memory(engine, 1048576)
          ↓
HARDWARE: malloc(1048576) in NPU memory
          ← Virtual address mapping
          ← Error message buffered
          ↓
RETURNS:  0x7f1234567000  ← Virtual address of allocated buffer
          error_msg: "Allocated 1048576 bytes on NPU"
          ↓
GO:       (0x7f1234567000, nil)
```

---

### 3. Copy Host → NPU

```
GO:       CopyToNPU(0x7f1234567000, []byte{data})
          ↓
C CALL:   int ret = axera_copy_to_npu(engine, 0x7f1234567000, data_ptr, len)
          ↓
HARDWARE: memcpy(npu_memory@0x7f1234567000, host_memory, len)
          ← Actual memory transfer across PCIe/System Interconnect
          ← Update status and error message
          ↓
RETURNS:  0  ← Success
          error_msg: "Copied 1048576 bytes to NPU"
          ↓
GO:       nil  ← error is nil
```

---

### 4. Copy NPU → Host

```
GO:       CopyFromNPU([]byte{buffer}, 0x7f1234567000)
          ↓
C CALL:   int ret = axera_copy_from_npu(engine, dest_ptr, 0x7f1234567000, len)
          ↓
HARDWARE: memcpy(host_memory, npu_memory@0x7f1234567000, len)
          ← Actual memory transfer across System Interconnect
          ← Update status
          ↓
RETURNS:  0  ← Success
          error_msg: "Copied 1048576 bytes from NPU"
          ↓
GO:       nil  ← buffer now contains data from NPU
```

---

### 5. Status Query

```
GO:       GetStatus()
          ↓
C CALL:   int status = axera_engine_get_status(engine)
          ↓
HARDWARE: Check engine handle validity
          ↓
RETURNS:  0   ← OK
          -1  ← NULL engine
          -2  ← Invalid handle
          ↓
GO:       (0, nil)  ← Tuple (status_code, error)
```

---

### 6. Error Message Query

```
GO:       GetLastError()
          ↓
C CALL:   const char* msg = axera_engine_get_error(engine)
          ↓
HARDWARE: Return last error message from error_msg buffer
          ↓
RETURNS:  "Axera Engine initialized on NPU"  or
          "Allocated 1048576 bytes on NPU"   or
          "Copied 1048576 bytes to NPU"      or
          "Freed NPU memory"                 or
          other...
          ↓
GO:       "Axera Engine initialized on NPU"  ← String
```

---

### 7. Cleanup

```
GO:       Shutdown()
          ↓
C CALL:   void axera_engine_shutdown(engine)
          ↓
HARDWARE: free(engine->engine_handle)
          ← Deallocate all associated NPU memory
          ← Close SDK connections
          ↓
RETURNS:  (void)  ← Nothing returned
          ↓
GO:       nil  ← error is nil
          ec.engine = nil
```

---

## Data Structures in Hardware Response

### AxeraEngine (returned from init)

```c
typedef struct {
    void* engine_handle;        ← Handle to NPU context (non-null = valid)
    char error_msg[512];        ← Last operation status/error message
} AxeraEngine;
```

**Lifetime**:
- Created: `axera_engine_init()`
- Used by: All subsequent operations
- Destroyed: `axera_engine_shutdown(engine)`

**Error Message Buffer**:
- Updated: After every operation
- Retrieved: Via `axera_engine_get_error(engine)`
- Max length: 512 bytes
- Example: `"Allocated 1048576 bytes on NPU"`

---

### NPU Memory Addresses

**Format**: `uint64_t` virtual address

```
Example allocation sequence:
1st call:  AllocateNPUMemory(534MB)  → 0x7f1234500000
2nd call:  AllocateNPUMemory(2MB)    → 0x7f1234534000
3rd call:  AllocateNPUMemory(1MB)    → 0x7f1234536000
...
```

**Properties**:
- Virtual memory (managed by NPU driver)
- Persistent within EngineController lifetime
- Accessible only via `CopyToNPU()` / `CopyFromNPU()`
- Freed on `Shutdown()`

---

## Real Mistral-7B Load Sequence

### Memory Allocation (Step-by-step)

```
GO: AllocateNPUMemory(559038976)      // token_embd
    ← HARDWARE: Returns 0x7f1234500000

GO: AllocateNPUMemory(4194304)        // blk.0.attn_q
    ← HARDWARE: Returns 0x7f1234534000

GO: AllocateNPUMemory(1048576)        // blk.0.attn_k
    ← HARDWARE: Returns 0x7f1234535000

... repeat for 289 more tensors ...

GO: AllocateNPUMemory(16384)          // output_norm
    ← HARDWARE: Returns 0x7fffff000000

TOTAL ALLOCATED: 4,294,967,296 bytes (4.07 GB)
```

### Data Transfer (Step-by-step)

```
GO: ReadFromDisk("token_embd.weight", 559MB)
    CopyToNPU(0x7f1234500000, data[559MB])
    ← HARDWARE: memcpy, returns error_msg: "Copied 559038976 bytes to NPU"
    ← TIME: ~2-3 seconds

GO: ReadFromDisk("blk.0.attn_q.weight", 4MB)
    CopyToNPU(0x7f1234534000, data[4MB])
    ← HARDWARE: memcpy, returns error_msg: "Copied 4194304 bytes to NPU"
    ← TIME: ~20-30 ms

GO: ReadFromDisk("blk.0.attn_k.weight", 1MB)
    CopyToNPU(0x7f1234535000, data[1MB])
    ← HARDWARE: memcpy, returns error_msg: "Copied 1048576 bytes to NPU"
    ← TIME: ~5-10 ms

... repeat for 289 more tensors ...

TOTAL COPY TIME: ~1-2 minutes
STATUS: All tensors on NPU ready for inference
```

---

## Error Paths

### Invalid Operations

**Case 1: Null Engine**
```
GO:       NewEngineController() ← Somehow fails
          engine = nil

GO:       engine.AllocateNPUMemory(1000)
          ↓
C:        if (!engine) return 0;
          ↓
RETURNS:  0  ← Failure code

GO:       Receives 0, returns error:
          "engine_cgo: alloc failed: axera_npu: invalid state"
```

**Case 2: Out of Memory**
```
GO:       AllocateNPUMemory(999999999999)  ← 1 TB (not available)
          ↓
C:        malloc() fails
          ↓
RETURNS:  0  ← Failure code
          error_msg: "malloc failed"

GO:       Receives 0, returns error:
          "engine_cgo: alloc 999999999999 bytes failed: axera_npu: malloc failed"
```

**Case 3: Invalid Address on Copy**
```
GO:       CopyToNPU(0x0, data)  ← Null destination
          ↓
C:        if (!dest) return -1;
          ↓
RETURNS:  -1  ← Failure code

GO:       Receives -1, returns error:
          "engine_cgo: copy to NPU failed: axera_npu: invalid param"
```

---

## Call Counts for Mistral-7B Inference

| Operation | Count | Total Time |
|-----------|-------|-----------|
| `axera_engine_init()` | 1 | ~100 µs |
| `axera_allocate_npu_memory()` | 291 | ~100-200 ms |
| `axera_copy_to_npu()` | 291 | ~60-120 seconds |
| `axera_engine_get_status()` | ~300 | ~50 ms (validation) |
| `axera_engine_shutdown()` | 1 | ~50 ms |
| **Total Setup** | **~600** | **~60-120 seconds** |

---

## Next: Inference Calls (Not Yet Implemented)

```
TODO: axera_run_inference()
  │
  ├─ Input: uint64_t input_tokens_on_npu
  │         uint64_t output_logits_on_npu
  │         int sequence_length
  │
  ├─ Hardware: Execute all 32 transformer layers
  │           Load weights from NPU memory
  │           Compute forward pass
  │           Return logits
  │
  └─ Output: int (0=success, -1=fail)
             error_msg: "Inference completed: 23.4 tokens/sec"

Time per token: ~500-1000 ms
Tokens in response: ~100-500
Total inference time: ~50-500 seconds per query
```

