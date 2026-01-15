---
title: "Re-integration of Axera LLM8850 TPU Accelerator"
summary: "Guide to re-enabling and integrating the Axera NPU into the Fluxibri cluster"
updated: 2026-01-15
---

# Re-integration of Axera LLM8850 TPU Accelerator

If the Axera HAT was previously disabled software-wise, follow these steps to re-enable it and integrate it as a cluster resource.

## 1. Enable Hardware Interface

On the control plane node (`raspillm8850` / `192.168.1.12`):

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
   kubectl get node raspillm8850 -o jsonpath='{.status.allocatable}'
   ```

   Look for `axera.com/gpu` or similar custom resource keys.

3. Set `AXERA_ENABLE=1` in your `.env.local` to allow the Fluxibri orchestrator to route tasks to this chip.

## 6. Testing

Run a smoke test via the internal CLI:

```bash
./ask.sh "Hello, this is a test for the Axera TPU." --backend axera
```
