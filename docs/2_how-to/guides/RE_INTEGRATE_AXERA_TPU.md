---
title: "Re-integration of Axera LLM8850 TPU Accelerator"
summary: "Guide to re-enabling and integrating the Axera NPU into the Fluxibri cluster"
updated: 2026-01-15
---

# Re-integration of Axera LLM8850 TPU Accelerator

If the Axera HAT was previously disabled software-wise, follow these steps to re-enable it and integrate it as a cluster resource.

## 1. Enable Hardware Interface

On the control plane node (`control-plane` / `<CONTROL_PLANE_IP>`):

1. Edit `/boot/firmware/config.txt`:

   ```bash
   sudo nano /boot/firmware/config.txt
   ```

2. Ensure or add the following line in the `[all]` section:

   ```ini
   dtparam=pciex1_gen=3
   ```

3. Reboot the Pi:

   ```bash
   sudo reboot
   ```

## 2. Verify Hardware Detection

After reboot, verify the device is visible on the PCIe bus:

```bash
lspci | grep -i Axera
```

Expected output: `Multimedia video controller: Axera Semiconductor Co., Ltd Device 0650`

## 3. Install/Update Kernel Modules

The Axera NPU requires specific out-of-tree kernel modules. If they were failing due to a kernel update (check `dmesg`), they must be re-compiled or updated.

1. Navigate to the Axera SDK or driver directory (usually `/opt/axera/` or similar).
2. Rebuild modules if necessary (depends on the specific SDK version).
3. Manually test loading:

   ```bash
   sudo modprobe axcl_host
   ```

## 4. Enable Background Services

Start the inference and tokenizer services:

```bash
sudo systemctl enable --now axera-main_api axera-tokenizer
```

Verify health:

```bash
curl -X POST http://127.0.0.1:8000/health
curl http://127.0.0.1:12345/get_uid
```

## 5. K8s Resource Integration

1. Ensure the **Axera Device Plugin** is running in the cluster:

   ```bash
   kubectl apply -k deploy/k3s/core/device-plugins/
   ```

2. Check if the node reports the resource:

   ```bash
   kubectl get node control-plane -o jsonpath='{.status.allocatable}'
   ```

   Look for `axera.com/gpu` or similar custom resource keys.

3. Set `AXERA_ENABLE=1` in your `.env.local` to allow the Fluxibri orchestrator to route tasks to this chip.

## Progress Report & Project Plan (as of 2026-01-15)

The re-integration of the Axera AX650N NPU accelerator for LLM inference is well advanced. We have completed the hardware connection and basic initialization phase and are now in the model loading optimization phase.

### 1. Achieved Milestones (Progress Report)

We have overcome significant hurdles in hardware initialization and software infrastructure:

*   **Hybrid Tokenizer Bridge (`axera_hybrid_server.py`)**:
    *   Successfully implemented a Flask-based tokenizer server.
    *   Bridges the missing native tokenization in the C++ binary by providing token IDs via HTTP.
    *   Supports `get_uid`, `bos_id`, `eos_id` and `encode`/`decode` endpoints.
*   **AXCL Context Management (Fix Error 83)**:
    *   Resolved the "Thread hasn't binded any context yet" issue.
    *   Modified `main_api.cpp` so that a global context is created in `main()` and bound in worker threads via `axclrtSetCurrentContext`.
*   **Model Parameter Calibration**:
    *   Identified correct geometry for Qwen3-0.6B: `tokens_embed_num=151936`, `tokens_embed_size=1024` (calibrated based on the 311MB embedding file).
    *   Hardware targeting: Device 1 identified as the active PCIe slot (Device 0 is "not connected").
*   **System Initialization**:
    *   Implemented the correct AXCL HAL startup sequence: `axclInit` -> `AXCL_SYS_Init` -> `AXCL_ENGINE_Init`.
*   **Code Integrity**:
    *   Recovered and successfully compiled `main_api.cpp` after corruption during a patch attempt.
*   **Model Localization**:
    *   Successfully located model assets under `/mnt/ssd/models/axera/qwen3-1.7b` and `/opt/m5stack/data/qwen3-0.6B-ax630c`.

### 2. Current Blockers & Challenges

The final blocker is an **engine-level incompatibility**:

1.  **Version Mismatch (Error 0x80010007)**: `AX_ENGINE_CreateHandle` fails. This is because the available Qwen3 models were built with a newer version of the Pulsar2 compiler (v4.0+) than the AXCL runtime installed on the system (v3.6.4) supports.
2.  **Hardware Cross-Compile**: The model in `/opt/m5stack` was compiled specifically for the `AX630C` chip, while the hardware is an `AX650N`.

### 3. Detailed Project Plan (Next Steps)

We now follow this structured process to bring inference into production:

| Stage | Action | Goal |
| :--- | :--- | :--- |
| **Step 1** | **SDK Upgrade Research** | Check if an AXCL v4.0 runtime for the AX650N PCIe board is available to load the new Pulsar2 models. |
| **Step 2** | **Model Recompilation** | If no SDK upgrade is available: recompile the Qwen models with Pulsar2 v3.6.4-compatible tools. |
| **Step 3** | **Inference Integration** | Run test queries via `curl` to `localhost:8000/api/chat` to verify response quality once the model loads. |
| **Step 4** | **Systemd Hardening** | Create final unit files for `axera-inference` and `axera-tokenizer` with dependency management. |
| **Step 5** | **Monitoring Integration** | Integrate Axera metrics into the Fluxibri Grafana dashboard. |

### 4. Current Working Commands (Copy-Paste)

To continue directly, the following commands are relevant:

**Check Tokenizer Bridge:**
```bash
ssh <user>@<CONTROL_PLANE_IP> "pgrep -f axera_hybrid_server.py || nohup python3 /home/<user>/ax-llm/axera_hybrid_server.py > tokenizer.log 2>&1 &"
```

**Inference Server starten (mit absoluten Pfaden):**
```bash
ssh <user>@<CONTROL_PLANE_IP> "cd /home/<user>/ax-llm/build && ./main_api \
--axmodel_num 40 \
--template_filename_axmodel /home/<user>/ax-llm/models/qwen3-0b6/axmodel/qwen2_5_0_6b_p96_l40_v2_d1024_dec_%d.axmodel \
--filename_post_axmodel /home/<user>/ax-llm/models/qwen3-0b6/axmodel/qwen2_5_0_6b_p96_l40_v2_d1024_post.axmodel \
--url_tokenizer_model http://127.0.0.1:8081 \
--filename_tokens_embed /home/<user>/ax-llm/models/qwen3-0b6/axmodel/qwen2_5_0_6b_p96_l40_v2_d1024_embed.bin \
--tokens_embed_num 151936 \
--tokens_embed_size 1024 \
--devices 1"
```

## 6. Testing

Run a smoke test via the internal CLI:

```bash
./ask.sh "Hello, this is a test for the Axera TPU." --backend axera
```
