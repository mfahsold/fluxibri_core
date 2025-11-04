---
title: "KubeAI Worker Optimization on Raspberry Pi 5"
summary: Hardening and tuning steps for running KubeAI CPU workers on 16 GB Raspberry Pi 5 nodes
updated: 2025-11-04
---

This guide documents best practices for preparing a Raspberry Pi 5 (16 GB RAM) as a CPU worker within the Fluxibri/KubeAI stack. The focus is on reliable inference for quantized 7 B models (e.g., Mistral, Qwen) and consistent integration with the existing automation and monitoring profiles.

> **Note**  
> These steps assume SSH access with sudo privileges. Always back up your configuration before applying kernel or firmware updates.

## 1. Base System Preparation

- **OS Image**: Use Raspberry Pi OS 64-bit (Debian Bookworm) or Ubuntu Server 24.04 LTS ARM64. Keep firmware updated:
  ```bash
  sudo apt update && sudo apt full-upgrade -y
  sudo rpi-eeprom-update -a
  ```
- **Filesystem & Storage**:
  - Prefer NVMe over SD for model storage; mount under `/mnt/models` or the Fluxibri `MODEL_CACHE`.
  - Add the mount to `/etc/fstab` with `noatime` to reduce write amplification.
- **Swap Space**:
  - Increase swap to 8 GB for model downloads and transient spikes:
    ```bash
    sudo dphys-swapfile swapoff
    echo "CONF_SWAPSIZE=8192" | sudo tee /etc/dphys-swapfile
    sudo dphys-swapfile setup && sudo dphys-swapfile swapon
    ```

## 2. Power, Cooling, and Kernel Tuning

- Install the official active cooler; set the CPU governor to `performance` for inference windows:
  ```bash
  echo performance | sudo tee /sys/devices/system/cpu/cpu*/cpufreq/scaling_governor
  ```
- Enable `cgroup` controllers (needed for Kubernetes/KubeAI). Append to `/boot/firmware/cmdline.txt` (single line):
  ```
  cgroup_enable=cpuset cgroup_memory=1 cgroup_enable=memory
  ```
- Reboot to apply.

## 3. Container Runtime & KubeAI Worker Profile

- **Docker/Containerd**: Follow Fluxibri docs for installing Docker Engine. Ensure `--exec-opt native.cgroupdriver=systemd`.
- **Worker Configuration**:
  - In the KubeAI Helm values or docker compose overrides, define a CPU worker profile:
    ```yaml
    worker:
      resources:
        limits:
          cpu: 4
          memory: 14Gi
      env:
        LLAMA_THREADS: "4"
        MODEL_CACHE: "/models"
    ```
  - Mount the shared model cache (`/mnt/models`) into the worker container.
- **Quantized Models**:
  - Use Q4 or Q5 GGUF builds (TheBloke repositories). Copy once to the shared volume and re-use across workers.
  - Update the worker environment (e.g., `LLAMA_CPP_MODEL` or `LLMD_SMALL_MODEL`) to point to the GGUF file.

## 4. Performance Tweaks

- **BLAS/ARM Optimizations**:
  - Build llama.cpp with `-DLLAMA_NATIVE=ON -DLLAMA_BUILD_SERVER=ON`.
  - For multi-threaded CPU inference, cap threads to the number of performance cores (4 on Pi 5). Test with:
    ```bash
    ./build/bin/llama-cli -m /models/mistral-7b.Q4_0.gguf -p "warmup" -t 4
    ```
- **Temperature Monitoring**: Use `vcgencmd measure_temp` or integrate with Prometheus node exporter (`textfile` collector) to track throttling.
- **Pinned CPU Sets**: Optionally pin the worker container to performance cores only (0-3) using Docker’s `cpuset-cpus` for predictable latency.

## 5. Model Warm-Up and Caching

- Preload models during boot via systemd service:
  ```bash
  /usr/local/bin/llama-cli -m /models/mistral-7b.Q4_0.gguf -p "warmup" -n 16 >/dev/null
  ```
- Synchronize the model cache from a master node (rsync or rclone) to avoid repeated downloads. Schedule via cron or n8n workflow.

## 6. Monitoring & Alerting

- Enable the Fluxibri monitoring profile so Prometheus scrapes the worker metrics (`PROM_PORT`).
- Add Node Exporter (ARM build) or use `prometheus-node-exporter` to track CPU, temp, and storage.
- Configure alerts for:
  - Temperature > 80 °C.
  - Swap usage > 20%.
  - Worker inference latency SLA breaches.

## 7. Validation Checklist

1. `docker compose --profile automation ps` shows n8n/Postgres healthy (if used).
2. KubeAI CPU worker registers successfully (check API `/v1/models` and worker health endpoint).
3. Test prompt execution < 15 s for quantized 7 B model:
   ```bash
   curl -X POST http://kubeai-worker:8000/v1/chat/completions \
     -H "Authorization: Bearer $TOKEN" \
     -H "Content-Type: application/json" \
     -d '{"model":"mistral-7b-q4","messages":[{"role":"user","content":"Say hello from Pi 5"}]}'
   ```
4. Check Grafana panels for CPU, load, and inference throughput.

## References & Further Reading

- Raspberry Pi Documentation: CPU tuning, cgroups, and NVMe setup (https://www.raspberrypi.com/documentation)
- llama.cpp optimization notes for ARM devices (community benchmarks)
- Fluxibri Monitoring Guide and n8n Setup guides in this repository

Stay aligned with the KubeAI worker definitions when adding new nodes—keep environment variables, logging, and metric exporters consistent so the central stack can monitor every Pi.
