---
title: "Montage-AI GPU Acceleration Requirements"
summary: "Technical requirements for enabling AMD GPU acceleration and missing features in montage-ai v0.4.0"
updated: 2025-12-03
---

# Montage-AI v0.4.0 - GPU Acceleration & Missing Features

## Executive Summary

Die aktuelle montage-ai Version (0.3.0) läuft im Fluxibri K3s Cluster auf dem AMD GPU Server (`codeai-fluxibriserver`), nutzt aber die GPU **nicht** für Beschleunigung. Dieses Dokument beschreibt die notwendigen Änderungen für v0.4.0.

## Aktuelle Infrastruktur

| Komponente           | Status               | Details                                |
| -------------------- | -------------------- | -------------------------------------- |
| **Server**           | ✅ Verfügbar          | `codeai-fluxibriserver` (192.168.1.16) |
| **GPU**              | ✅ Hardware vorhanden | AMD GPU mit ROCm-Support               |
| **GPU Device Files** | ✅ Gemounted          | `/dev/dri/renderD128`, `/dev/kfd`      |
| **K8s GPU Plugin**   | ✅ Installiert        | `amd-gpu-device-plugin-daemonset`      |
| **GPU Limit**        | ✅ Zugewiesen         | `amd.com/gpu: 1` im Pod                |
| **Resources**        | ✅ Konfiguriert       | 40GB RAM, 7 CPUs                       |

## Fehlende Komponenten

### 1. PyTorch mit ROCm-Support ❌

**Problem:** PyTorch ist nicht installiert. ML-basierte Features (LLM Clip Selection, AI Director) können nicht GPU-beschleunigt werden.

**Lösung für Dockerfile:**
```dockerfile
# Option A: ROCm Base Image (empfohlen)
FROM rocm/pytorch:rocm6.1_ubuntu22.04_py3.10_pytorch_2.1.2

# Option B: pip install mit ROCm wheels
RUN pip install torch torchvision torchaudio \
    --index-url https://download.pytorch.org/whl/rocm6.1
```

**Test nach Installation:**
```python
import torch
print(f"ROCm available: {torch.cuda.is_available()}")  # True bei ROCm
print(f"GPU count: {torch.cuda.device_count()}")
print(f"GPU name: {torch.cuda.get_device_name(0)}")
```

### 2. FFmpeg ohne vidstab-Support ❌

**Problem:** Das conda-FFmpeg wurde ohne `--enable-libvidstab` kompiliert. Video-Stabilisierung fällt auf den minderwertigen `deshake` Filter zurück.

**Aktuelle FFmpeg-Konfiguration (Auszug):**
```
configuration: ... --enable-libx264 --enable-libx265 --enable-vulkan ...
# FEHLT: --enable-libvidstab
```

**Log-Beweis:**
```
⚖️ Stabilizing temp_clip_0_3884.mp4...
⚠️ vidstab not available - falling back to deshake filter
```

**Lösung:** FFmpeg from source bauen oder statisches Binary verwenden:
```dockerfile
# Option A: Debian FFmpeg (hat vidstab)
RUN apt-get install -y ffmpeg

# Option B: Static build mit vidstab
RUN wget https://johnvansickle.com/ffmpeg/releases/ffmpeg-release-amd64-static.tar.xz && \
    tar xf ffmpeg-release-amd64-static.tar.xz && \
    mv ffmpeg-*-static/ffmpeg /usr/local/bin/ && \
    rm -rf ffmpeg-*
```

**Verifizierung:**
```bash
ffmpeg -filters 2>&1 | grep vidstab
# Erwartet: vidstabdetect, vidstabtransform
```

### 3. Vulkan Runtime Environment ❌

**Problem:** Vulkan funktioniert nicht korrekt im Container (fehlende Display-Variablen für headless GPU compute).

**Log:**
```
'DISPLAY' environment variable not set... skipping surface info
error: XDG_RUNTIME_DIR is invalid or not set in the environment.
```

**Lösung für Dockerfile/K8s:**
```dockerfile
ENV VK_ICD_FILENAMES=/usr/share/vulkan/icd.d/radeon_icd.x86_64.json
ENV DISPLAY=:0
ENV XDG_RUNTIME_DIR=/tmp/runtime-root
RUN mkdir -p /tmp/runtime-root && chmod 700 /tmp/runtime-root
```

**Kubernetes Deployment Patch:**
```yaml
env:
  - name: VK_ICD_FILENAMES
    value: "/usr/share/vulkan/icd.d/radeon_icd.x86_64.json"
  - name: AMD_VULKAN_ICD
    value: "RADV"
```

### 4. ROCm Runtime Libraries ❌

**Problem:** ROCm ist nicht installiert. Die GPU kann nicht für OpenCL/HIP Compute genutzt werden.

**Lösung für Dockerfile:**
```dockerfile
# ROCm 6.1 Repository
RUN wget https://repo.radeon.com/amdgpu-install/6.1/ubuntu/jammy/amdgpu-install_6.1.60100-1_all.deb && \
    apt-get install -y ./amdgpu-install_6.1.60100-1_all.deb && \
    amdgpu-install -y --usecase=rocm,hip --no-dkms && \
    rm amdgpu-install_6.1.60100-1_all.deb

# Verifizierung
RUN rocm-smi && hipcc --version
```

## Vorgeschlagenes Dockerfile v0.4.0

```dockerfile
# Stage 1: ROCm Base mit PyTorch
FROM rocm/pytorch:rocm6.1_ubuntu22.04_py3.10_pytorch_2.1.2

# System dependencies + vidstab
RUN apt-get update && apt-get install -y \
    libvidstab-dev \
    libsndfile1 \
    libgl1 \
    mesa-vulkan-drivers \
    vulkan-tools \
    imagemagick \
    nodejs \
    npm \
    && rm -rf /var/lib/apt/lists/*

# FFmpeg mit vidstab (Debian version oder static build)
RUN apt-get update && apt-get install -y ffmpeg && rm -rf /var/lib/apt/lists/*

# Vulkan headless environment
ENV VK_ICD_FILENAMES=/usr/share/vulkan/icd.d/radeon_icd.x86_64.json
ENV XDG_RUNTIME_DIR=/tmp/runtime-root
RUN mkdir -p /tmp/runtime-root && chmod 700 /tmp/runtime-root

# cgpu für Cloud GPU fallback
RUN npm install -g cgpu

# Real-ESRGAN (Vulkan-basiert, bereits funktional)
# ... (bestehender Code)

WORKDIR /app
COPY requirements.txt .
RUN pip install --no-cache-dir -r requirements.txt

COPY src/ /app/src/
COPY pyproject.toml .
RUN pip install --no-cache-dir -e .

ENTRYPOINT ["python", "-u", "-m", "montage_ai.editor"]
```

## requirements.txt Ergänzungen

```txt
# Existing...
moviepy==1.0.3
opencv-python-headless
# ...

# NEU: GPU Acceleration
# torch bereits im base image (ROCm)
# torchvision bereits im base image

# NEU: Optional ML features
# transformers>=4.35.0  # Für LLM-basierte Clip Selection
# accelerate>=0.24.0    # Für verteiltes Training/Inference
```

## Kubernetes Deployment Updates

```yaml
# deploy/k3s/montage-ai/deployment.yaml
spec:
  template:
    spec:
      containers:
        - name: montage-ai-web
          env:
            # Vulkan headless
            - name: VK_ICD_FILENAMES
              value: "/usr/share/vulkan/icd.d/radeon_icd.x86_64.json"
            - name: AMD_VULKAN_ICD
              value: "RADV"
            - name: XDG_RUNTIME_DIR
              value: "/tmp/runtime-root"
            # ROCm
            - name: HIP_VISIBLE_DEVICES
              value: "0"
            - name: ROCR_VISIBLE_DEVICES
              value: "0"
          resources:
            limits:
              amd.com/gpu: "1"
              memory: "40Gi"
              cpu: "7"
          securityContext:
            # Für GPU-Zugriff
            privileged: false
            capabilities:
              add: ["SYS_PTRACE"]
```

## Validierungsschritte nach Update

```bash
# 1. PyTorch + ROCm
kubectl exec -n montage-ai deployment/montage-ai-web -- python3 -c "
import torch
print(f'ROCm: {torch.cuda.is_available()}')
print(f'Device: {torch.cuda.get_device_name(0) if torch.cuda.is_available() else \"N/A\"}')
"

# 2. FFmpeg vidstab
kubectl exec -n montage-ai deployment/montage-ai-web -- ffmpeg -filters 2>&1 | grep vidstab

# 3. Vulkan
kubectl exec -n montage-ai deployment/montage-ai-web -- vulkaninfo --summary 2>&1 | grep -i amd

# 4. Real-ESRGAN GPU
kubectl exec -n montage-ai deployment/montage-ai-web -- realesrgan-ncnn-vulkan -i test.jpg -o out.jpg -g 0
```

## Performance-Erwartungen nach Upgrade

| Feature                 | Aktuell (CPU)    | Mit GPU          | Speedup      |
| ----------------------- | ---------------- | ---------------- | ------------ |
| Video Stabilization     | deshake (OK)     | vidstab (Besser) | Qualität +++ |
| Upscaling (Real-ESRGAN) | Vulkan (langsam) | Vulkan optimiert | 2-5x         |
| Scene Detection         | CPU OpenCV       | GPU OpenCV       | 3-10x        |
| LLM Clip Selection      | Disabled         | PyTorch ROCm     | Enabled      |
| Encoding (H.265)        | CPU libx265      | VAAPI/AMF        | 5-20x        |

## Timeline

1. **Phase 1** (Woche 1): PyTorch ROCm Base Image
2. **Phase 2** (Woche 1): FFmpeg mit vidstab
3. **Phase 3** (Woche 2): Vulkan Environment Fix
4. **Phase 4** (Woche 2): Validierung & Performance Tests

## Referenzen

- [ROCm PyTorch Installation](https://rocm.docs.amd.com/projects/install-on-linux/en/latest/how-to/3rd-party/pytorch-install.html)
- [FFmpeg vidstab Documentation](https://github.com/georgmartius/vid.stab)
- [AMD GPU Kubernetes Plugin](https://github.com/ROCm/k8s-device-plugin)
