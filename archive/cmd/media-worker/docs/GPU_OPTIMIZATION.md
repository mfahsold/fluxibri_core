---
title: "GPU & Performance Optimization"
summary: "GPU-Erkennung, Hardware-Beschleunigung und CPU-Parallelisierung für Fluxibri Video Editor"
updated: 2025-11-30
---

# GPU & Performance Optimization

## Übersicht

Der Fluxibri Video Editor erkennt automatisch verfügbare Hardware-Beschleunigung
und optimiert die Verarbeitung entsprechend.

## Unterstützte Hardware

| Hardware | Encoding | Decoding | Status |
|----------|----------|----------|--------|
| **NVIDIA GPU** (NVENC) | ✅ h264_nvenc | ✅ cuda | Vollständig |
| **Intel GPU** (VAAPI) | ✅ h264_vaapi | ✅ vaapi | Vollständig |
| **AMD GPU** (VAAPI) | ✅ h264_vaapi | ✅ vaapi | Vollständig |
| **Raspberry Pi** (V4L2) | ✅ h264_v4l2m2m | ✅ | ARM Hardware |
| **Qualcomm Adreno** (Vulkan) | ❌ | ✅ vulkan | Nur Decode |
| **Apple Silicon** | ❌ | ❌ | Docker-Limitation |

## GPU-Capabilities prüfen

```bash
# Vollständiger GPU-Check
./cmd/media-worker/scripts/check_gpu.sh

# JSON-Output für Scripts
./cmd/media-worker/scripts/check_gpu.sh --json

# Oder via CLI
./cmd/media-worker/edit.sh --gpu-check
```

### Beispiel-Output (Qualcomm Snapdragon X Elite)

```
🔍 Fluxibri Video Editor - GPU Capability Check

=== DRI Devices ===
   Found: by-path card1 renderD128 

=== Vulkan Check ===
   ✅ GPU: Adreno X1-85
   ✅ Vulkan Video Decode: Available
   ⚠️ Vulkan Video Encode: NOT available

=== VAAPI Check ===
   ⚠️ VAAPI: Not supported on this GPU

=== CPU Info ===
   CPU: ARM64 0x51
   Cores: 12
   ✅ NEON SIMD: Available (fast video processing)

============================================
RECOMMENDATIONS FOR FLUXIBRI VIDEO EDITOR
============================================

GPU: Adreno X1-85
CPU Cores: 12

⚠️ Hardware Encoding NOT Available
   Using CPU encoding with libx264
   Recommended: PARALLEL_ENHANCE=true MAX_PARALLEL_JOBS=10
✅ Hardware Decoding Available
   Add: -hwaccel vulkan
```

## Konfiguration

### Umgebungsvariablen

| Variable | Default | Beschreibung |
|----------|---------|--------------|
| `FFMPEG_THREADS` | `0` | Anzahl CPU-Threads (0 = auto) |
| `FFMPEG_PRESET` | `medium` | libx264 Preset (ultrafast/fast/medium/slow/veryslow) |
| `PARALLEL_ENHANCE` | `true` | Parallele Clip-Enhancement |
| `MAX_PARALLEL_JOBS` | `CPU-2` | Max parallele Enhancement-Jobs |
| `USE_GPU` | `auto` | GPU-Modus (auto/vulkan/v4l2/none) |

### Quality Presets

```bash
# Fast Preview (niedrige Qualität, schnell)
./edit.sh hitchcock --fast
# → FFMPEG_PRESET=ultrafast, ENHANCE=false

# Default (ausgewogen)
./edit.sh hitchcock
# → FFMPEG_PRESET=medium, ENHANCE=true

# High Quality (gut, langsamer)
./edit.sh hitchcock --hq
# → FFMPEG_PRESET=slow, STABILIZE=true

# Maximum Quality (beste Qualität, sehr langsam)
./edit.sh hitchcock --max
# → FFMPEG_PRESET=veryslow, STABILIZE=true, UPSCALE=true
```

## Performance-Tuning

### CPU-Parallelisierung

Bei fehlender GPU-Encoding-Unterstützung nutzt der Editor **parallele CPU-Verarbeitung**:

```
┌────────────────────────────────────────────────────────────┐
│                    VIDEO PROCESSING PIPELINE               │
├────────────────────────────────────────────────────────────┤
│                                                            │
│  ┌─────────┐    ┌─────────────────────────────────────┐   │
│  │ Scene   │    │      PARALLEL ENHANCEMENT           │   │
│  │ Detect  │───▶│  ┌───────┐ ┌───────┐ ┌───────┐     │   │
│  │ (CPU)   │    │  │ Job 1 │ │ Job 2 │ │ Job 3 │ ... │   │
│  └─────────┘    │  │enhance│ │enhance│ │enhance│     │   │
│                 │  └───────┘ └───────┘ └───────┘     │   │
│                 └─────────────────────────────────────┘   │
│                              │                            │
│                              ▼                            │
│                 ┌─────────────────────────────────────┐   │
│                 │        FINAL ENCODING               │   │
│                 │   FFmpeg libx264 (all CPU cores)    │   │
│                 └─────────────────────────────────────┘   │
│                                                            │
└────────────────────────────────────────────────────────────┘
```

### Empfohlene Einstellungen nach System

#### Qualcomm Snapdragon X Elite (12 Cores)
```bash
PARALLEL_ENHANCE=true
MAX_PARALLEL_JOBS=10
FFMPEG_THREADS=0
USE_GPU=auto  # Nutzt Vulkan für Decoding
```

#### Raspberry Pi 5 (4 Cores + V4L2 Hardware Encoder)
```bash
PARALLEL_ENHANCE=true
MAX_PARALLEL_JOBS=2
FFMPEG_THREADS=0
USE_GPU=v4l2  # Hardware Encoding!
```

#### Intel/AMD mit VAAPI
```bash
PARALLEL_ENHANCE=false  # GPU macht alles
USE_GPU=auto
```

#### NVIDIA GPU
```bash
PARALLEL_ENHANCE=false  # NVENC macht alles
USE_GPU=auto
```

## Docker mit GPU-Zugriff

### Standard (mit GPU-Erkennung)
```bash
docker run --rm \
  --device=/dev/dri \
  -e PARALLEL_ENHANCE=true \
  -e MAX_PARALLEL_JOBS=10 \
  -v $(pwd)/gallery_data:/data \
  fluxibri-video-editor:latest
```

### NVIDIA GPU (mit nvidia-container-toolkit)
```bash
docker run --rm \
  --gpus all \
  -e USE_GPU=auto \
  -v $(pwd)/gallery_data:/data \
  fluxibri-video-editor:latest
```

## Troubleshooting

### "Hardware Encoding NOT Available"

Das ist normal für viele ARM-Systeme (Qualcomm, Apple Silicon).
Der Editor fällt automatisch auf optimierte CPU-Verarbeitung zurück.

**Lösung**: Aktiviere `PARALLEL_ENHANCE=true` für maximale CPU-Auslastung.

### Niedrige CPU-Auslastung

```bash
# Prüfe aktuelle CPU-Auslastung
docker stats --no-stream $(docker ps -q --filter ancestor=fluxibri-video-editor:latest)

# Erhöhe Parallel-Jobs
MAX_PARALLEL_JOBS=$(nproc)  # Alle Cores nutzen
```

### VAAPI-Fehler: "vaInitialize failed"

VAAPI ist nicht auf allen GPUs verfügbar. Der Treiber `msm_drv_video.so` fehlt oft bei Qualcomm-Chips.

**Lösung**: Kein Problem, der Editor nutzt automatisch CPU-Encoding.

### Vulkan-Crash bei Encoding

Vulkan Video Encoding ist experimentell und crasht auf manchen GPUs.

**Lösung**: `USE_GPU=none` setzen für reine CPU-Verarbeitung.

## Monitoring

```bash
# Live CPU/Memory während der Verarbeitung
watch -n 1 'docker stats --no-stream --format "CPU: {{.CPUPerc}} | MEM: {{.MemUsage}}"'

# Detaillierte Logs
docker logs -f $(docker ps -q --filter ancestor=fluxibri-video-editor:latest)
```

## Siehe auch

- [README.md](./README.md) - Hauptdokumentation
- [check_gpu.sh](../scripts/check_gpu.sh) - GPU-Diagnose-Script
- [edit.sh](../edit.sh) - Simple CLI
