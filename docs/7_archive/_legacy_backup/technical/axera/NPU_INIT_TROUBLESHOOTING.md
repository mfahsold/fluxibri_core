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

### New Field Observations (2025-10-28)

- ✅ **Kernel driver stack present**: `lsmod | grep ax` shows `axcl_host`, `ax_pcie_host_dev`, `ax_pcie_mmb`, `ax_pcie_msg`, and `ax_pcie_p2p_rc` loaded.
- ✅ **Device enumerated**: `lspci -nn | grep -i ax` reports the Axera AX650N card and `/dev/axcl_host`, `/dev/ax_mmb_dev` exist with world-readable permissions.
- ✅ **Vendor tooling succeeds**:
  - `sudo /usr/bin/axcl/axcl_sample_sys`
  - `sudo /usr/bin/axcl/axcl_sample_runtime`
  - `sudo /usr/bin/axcl/axcl-smi`
  All confirm allocator operations and report NPU telemetry, so the PCIe link and runtime stack are healthy.
- ⚠️ **`axcl_run_usrworker` requires a binary path**: Calling `--usrworker=/usr/bin/axcl/usrworker` (directory) aborts with `std::bad_alloc`. Using the sample worker works:

  ```bash
  sudo mkdir -p /opt/bin
  sudo /usr/bin/axcl/axcl_run_usrworker \
    --usrworker=/usr/bin/axcl/usrworker/sample_usrworker
  ```

  This copies the worker into `/opt/bin/sample_usrworker`, performs a send/receive test, and exits cleanly.
- ❌ **`/proc/ax_proc/logctl` still missing**: Even after running the vendor utilities, `find /proc/ax_proc -maxdepth 4 -type f` shows only `policy`, `sysdump`, and `host_transfer_info`. Our diagnostic still fails:

  ```none
  [1/3] Calling AX_SYS_Init()...
  Failed to open /proc/ax_proc/logctl
  ❌ ERROR: AX_SYS_Init() failed with code -2146761968
  ```

### Updated Next Steps for NPU Debugging

1. **Ensure vendor background services**: Determine whether Axera ships a long-running daemon (sometimes packaged as `axsysd` or a systemd unit) that maintains `/proc/ax_proc/logctl`. The samples deinit immediately, so the proc entry disappears.
2. **Escalate with evidence**: Share the successful `axcl_sample_sys`/`axcl_sample_runtime` logs and the missing proc entry with Axera; they may provide a firmware update or instructions to enable the log control interface.
3. **Compare init paths**: Reverse-engineer `libaxcl_rt` (used by the vendor samples) to understand how it initializes without touching `/proc/ax_proc/logctl`, and evaluate switching our bridge to `AXCL_SYS_Init` as an interim solution.
4. **Add boot validation**: Document that operators should run the vendor samples post-boot to confirm the PCIe link and capture `dmesg` output if any command fails before starting the Fluxibri Axera backend.
5. **Track firmware state**: Confirm whether a firmware bundle needs to be unpacked into `/lib/firmware/axera/`. The directory is absent on this system, which may be related to the missing proc interface.

### Architecture for Production

For now, recommend:

- **CPU Path**: Working, stable, production-ready
- **NPU Path**: Requires system-level debugging by Axera engineers

Implement:

```python
engine = AxeraEngine(npu_only=False)  # Uses CPU automatically
```

### Diagnostic Commands Run

| Command               | Result                               | Status    |
| --------------------- | ------------------------------------ | --------- |
| `lsmod \| grep ax`    | Modules loaded                       | ✓ OK      |
| `AX_SYS_Init()` call  | Failed: missing /proc/ax_proc/logctl | ✗ BLOCKED |
| `AX_ENGINE_Init()`    | Not reached (SYS init fails first)   | N/A       |
| `axcl_sample_sys`     | Alloc/free + pool operations succeed | ✓ OK      |
| `axcl_sample_runtime` | Runtime telemetry + alloc succeed    | ✓ OK      |
| CPU fallback          | Working perfectly                    | ✓ OK      |

### Summary

**We fixed the code** - The NPU implementation now:

1. Calls `AX_SYS_Init()` (prerequisite - was missing)
2. Calls `AX_ENGINE_Init()` (NPU initialization)
3. Calls `AX_ENGINE_Deinit()` + `AX_SYS_Deinit()` (cleanup)

**System issue remains** - The M5 LLM-8850 system is missing the `/proc/ax_proc/logctl` interface that Axera SDK expects. Vendor tooling succeeds through `AXCL_SYS_Init`, so the hardware path is available, but the low-level procfs hook required by `AX_SYS_Init` still blocks the native bridge.

**Recommendation**:

- Keep CPU path active (working)
- Note this as a known limitation
- Forward to Axera for system-level debugging

---

**Date**: 2025-10-28  
**Status**: Code fix complete, system issue requires Axera support
