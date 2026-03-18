---
title: "Snapdragon X Elite NPU Runtime on Linux (Status)"
summary: "What is realistically available on Ubuntu ARM64 today, and where a usable NPU runtime would come from"
updated: 2026-03-18
---

## Field verification (2026-03-05)

End-to-end recheck on `codeai-ThinkPad-T14s-Gen-6` succeeded after fixing the offline USB installer bug where `.deb` filenames were passed to `apt` without `./` prefix.

## Operational note (2026-03-18)

The packaged `droid-juicer.service` on Snapdragon X Elite hosts is not safe to leave on the normal boot path. On `codeai-ThinkPad-T14s-Gen-6`, the service sat in Plymouth at "Extracting binary firmware..." for more than 23 minutes during boot before the machine had to be recovered via GRUB.

Recommended handling:

- Keep `droid-juicer.service` and `droid.juicer.service` masked.
- Run `qcom-firmware-extract` manually from a logged-in shell, not as a boot-time unit.
- Use a timeout when testing extraction, because systems without a suitable source partition can stall for a long time.
- Prefer the Lenovo/vendor firmware update path if manual extraction does not complete promptly.
- On `Lenovo ThinkPad T14s Gen 6 (LCD)`, package version `qcom-firmware-extract 16` can false-negative with `error: Device is currently not supported` because its matcher only accepts `Lenovo ThinkPad T14s Gen 6` without the `(LCD)` suffix.
- Local workaround in this repo: `scripts/ops/t14s-x1e-firmware-extract-workaround.sh` patches the matcher in a temporary copy of the extractor and can be used for a clean manual extraction run.

- **Installer fix:** `INSTALL_OFFLINE_X1E.sh` now passes local files as `./<file>.deb`, avoiding package-name resolution errors.
- **Kernel verified:** `6.19.0-10-qcom-x1e`
- **Firmware/package status:** X1E firmware path (`qcom/x1e80100/LENOVO/21N1`) present; verification script completed successfully.
- **ONNX Runtime providers (system Python):** `DnnlExecutionProvider`, `XnnpackExecutionProvider`, `CPUExecutionProvider`

Conclusion:

- **GPU inference:** usable/functional on this laptop (Adreno stack operational for Fluxibri worker role).
- **NPU inference (ORT QNN EP):** not yet available in this Linux setup; DSP/FastRPC plumbing exists, but QNN EP is still missing.

## Goal

Enable practical ML inference on the Snapdragon X Elite NPU (Hexagon/HTP) from Linux (Ubuntu ARM64).

## What we can already see on the machine

- DSPs are up via `remoteproc` (ADSP/CDSP running) and the kernel exposes FastRPC device nodes (e.g. `/dev/fastrpc-adsp`, `/dev/fastrpc-cdsp`).
- Those device nodes are currently `root:root` with restrictive permissions, so normal-user processes cannot talk to them without udev rules.

This proves “DSP plumbing exists”, but **it is not yet an ML runtime**.

## What “NPU runtime” actually means here

For Snapdragon NPUs, a usable inference stack typically needs Qualcomm’s user-space runtime libraries and toolchain (QNN / QAIRT) to compile/optimize graphs and to talk to the HTP backend.

- ONNX Runtime’s QNN Execution Provider explicitly requires the Qualcomm AI Engine Direct / QAIRT (QNN) SDK for source builds.
  - Docs: [QNN Execution Provider](https://onnxruntime.ai/docs/execution-providers/QNN-ExecutionProvider.html)
  - Build docs: [Build ORT with QNN EP](https://onnxruntime.ai/docs/build/eps.html#qnn)
  - QNN SDK download entry point referenced by ORT: [Qualcomm AI Engine Direct (QAIRT/QNN)](https://qpm.qualcomm.com/main/tools/details/qualcomm_ai_engine_direct)

## Reality check: what’s supported where (as of 2025-12)

### ONNX Runtime QNN EP

- Prebuilt packages are described as **Windows-only** (e.g. `onnxruntime-qnn` / `Microsoft.ML.OnnxRuntime.QNN`).
- Source build instructions list:
  - Windows (x86_64 / Arm64)
  - Linux (**x86_64**)
  - Android cross-build

Implication: **there is no documented, supported “Linux arm64” path for ORT QNN EP**. On an Ubuntu ARM64 Snapdragon X Elite device, you should assume NPU inference via ORT QNN EP is currently not a “just install/run” workflow.

### `hexagonrpcd` / `libhexagonrpc` (Ubuntu/Debian)

Ubuntu and Debian ship open-source plumbing for FastRPC:

- `hexagonrpcd`: “Daemon to communicate with Qualcomm DSPs”
  - Ubuntu: <https://packages.ubuntu.com/questing/hexagonrpcd>
- `libhexagonrpc0.3`: “Implementation of the FastRPC protocol — shared library”
  - Ubuntu: <http://packages.ubuntu.com/questing/libhexagonrpc0.3>
  - Debian: <https://packages.debian.org/sid/libhexagonrpc0.3>
- Upstream implementation / context:
  - <https://github.com/linux-msm/hexagonrpc>

What this is good for:

- Talking to DSP services that already exist on the remote side.
- Serving required files/firmware-style assets to DSPs (HexagonFS concept).

What this is **not**:

- A general-purpose ML inference runtime for the Hexagon HTP/NPU.

## Practical options (recommended)

1. If “NPU inference now” is the priority: use Windows-on-ARM on the device (or a Windows environment) and use the supported QNN/ORT tooling there.
2. If “Linux now” is the priority: treat NPU as **not yet available**, and use CPU + GPU (Turnip/Vulkan) acceleration where possible.
3. As a Linux stepping stone: install/test `hexagonrpcd` to validate that user-space can actually talk to FastRPC cleanly on this kernel/device. This validates the DSP communication path, but it does not magically provide the ML stack.

## Next experiments (low risk)

On Ubuntu 25.10 (questing), the packages exist (arm64 builds are provided). The next verification step is:

- Run the local smoke test script first: `./scripts/npu/hexagonrpc_smoketest.sh` (and then `sudo ./scripts/npu/hexagonrpc_smoketest.sh`).

```bash
sudo apt update
sudo apt install -y hexagonrpcd libhexagonrpc0.3
```

### What to expect after install

- `hexagonrpcd` should start as a systemd service.
- udev typically adjusts `/dev/fastrpc-*` to be group-owned by `fastrpc` with mode `0660`.
  - Add your user to that group for non-root access: `sudo usermod -aG fastrpc $USER` (then log out/in).
- It’s common to see log lines about missing Android-style files (e.g. `/vendor/etc/sensors/...` or `oemconfig.so`). That usually affects sensor-related DSP services and is not automatically “NPU inference”.

If you want, I can drive a minimal “FastRPC smoke test” plan next (still separate from ML inference).
