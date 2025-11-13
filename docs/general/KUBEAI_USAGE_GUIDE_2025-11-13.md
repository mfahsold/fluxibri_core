---
title: "KubeAI Usage Guide - GPU Sharing & Model Management"
date: 2025-11-13
audience: Users & Operators
---

# KubeAI Usage Guide
**How to use LLM Models and ComfyUI with shared GPU resources**

## Overview

Das Fluxibri Cluster teilt sich eine **AMD RX 7900 XT (20GB VRAM)**. Da nur eine GPU verfügbar ist, müssen LLM Models und ComfyUI zeitlich geteilt werden (GPU Time-Sharing).

**Default Status**:
- **LLM Models** (qwen2-5-7b, qwen2-5-14b, qwen2-5-coder-7b): GPU **RESERVED**
- **ComfyUI**: Scaled down (replicas=0), GPU **NOT RESERVED**

---

## 1. LLM Models nutzen (OpenWebUI, n8n)

### Verfügbare Models

| Model              | Größe | Hardware | Use Case                | Startup Time | Status |
|--------------------|-------|----------|-------------------------|--------------|--------|
| **qwen2-5-7b**     | 7B    | AMD GPU  | General Purpose, Default| Always Ready | HOT ✅  |
| **qwen2-5-coder-7b** | 7B  | AMD GPU  | Code Generation         | ~30s         | WARM   |
| **qwen2-5-14b**    | 14B   | AMD GPU  | Complex Reasoning       | ~60s         | COLD   |

### OpenWebUI

**URL**: https://openwebui.fluxibri.lan

**Model Auswahl**:
- **Standard Chat**: Nutze `qwen2-5-7b` (immer ready, schnell)
- **Coding**: Wähle `qwen2-5-coder-7b` (startet automatisch wenn nötig)
- **Complex Analysis**: Wähle `qwen2-5-14b` (längere Startup-Zeit)

**Performance**:
- TTFT (Time to First Token): 200-500ms (qwen-7b), 500-1000ms (qwen-14b)
- Throughput: 20-30 tokens/sec

### n8n Workflows

**Endpoint**: http://kubeai.kubeai-system.svc.cluster.local/openai/v1

**Model in Workflow**:
```json
{
  "model": "qwen2-5-7b",
  "messages": [
    {"role": "user", "content": "Your prompt here"}
  ],
  "temperature": 0.7,
  "max_tokens": 1000
}
```

**Auto-Selection**:
- Für Code-Tasks: `qwen2-5-coder-7b`
- Für Standard-Tasks: `qwen2-5-7b`
- Für Complex Analysis: `qwen2-5-14b`

---

## 2. ComfyUI nutzen (Image Generation)

### Manual Start/Stop

ComfyUI ist standardmäßig **scaled down** (replicas=0) um GPU für LLM Models freizugeben.

**ComfyUI starten**:
```bash
kubectl scale deployment -n kubeai-system comfyui --replicas=1

# Warten bis ready (~30-60s)
kubectl wait --for=condition=available deployment/comfyui -n kubeai-system --timeout=120s

# Check Status
kubectl get pods -n kubeai-system | grep comfyui
```

**ComfyUI nutzen**:
- URL: https://comfyui.fluxibri.lan
- Port-Forward: `kubectl port-forward -n kubeai-system svc/comfyui 8188:8188`
- Browse: http://localhost:8188

**ComfyUI stoppen** (GPU freigeben für LLMs):
```bash
kubectl scale deployment -n kubeai-system comfyui --replicas=0
```

### Verfügbare Models

#### SDXL Lightning (Fast - 4 Steps)
**Location**: `/workspace/ComfyUI/models/checkpoints/sdxl_lightning_4step.safetensors`

**Performance**:
- Resolution: 1024x1024
- Steps: 4-8
- Generation Time: ~3-5s per image
- Quality: Good (fast iterations)

**Use Case**: Schnelle Prototypen, Iterationen, Konzept-Tests

#### SDXL 1.0 (Quality - Base + Refiner)
**Location**:
- Base: `/workspace/ComfyUI/models/checkpoints/sd_xl_base_1.0.safetensors`
- Refiner: `/workspace/ComfyUI/models/checkpoints/sd_xl_refiner_1.0.safetensors`

**Performance**:
- Resolution: 1024x1024
- Steps: 30 (Base) + 15 (Refiner)
- Generation Time: ~25-30s per image
- Quality: Excellent (high detail)

**Use Case**: Finale High-Quality Images, Produktions-Output

### Workflow Templates

#### Lightning Workflow (Fast)
```json
{
  "checkpoint": "sdxl_lightning_4step.safetensors",
  "steps": 4,
  "cfg_scale": 1.0,
  "sampler": "euler_ancestral",
  "scheduler": "sgm_uniform",
  "width": 1024,
  "height": 1024
}
```

#### Quality Workflow (Base + Refiner)
```json
{
  "base_checkpoint": "sd_xl_base_1.0.safetensors",
  "refiner_checkpoint": "sd_xl_refiner_1.0.safetensors",
  "base_steps": 30,
  "refiner_steps": 15,
  "cfg_scale": 7.0,
  "sampler": "dpmpp_2m_sde",
  "scheduler": "karras",
  "width": 1024,
  "height": 1024
}
```

---

## 3. GPU Management

### Aktueller GPU Status

**Check verfügbare GPU Capacity**:
```bash
kubectl get node codeai-fluxibriserver -o json | jq '.status.allocatable."amd.com/gpu"'
# Output: "1"  (1 GPU verfügbar)

kubectl get node codeai-fluxibriserver -o json | jq '.status.capacity."amd.com/gpu"'
# Output: "1"  (1 GPU total)
```

**Check welche Pods GPU nutzen**:
```bash
kubectl get pods -n kubeai-system -o=custom-columns='NAME:.metadata.name,GPU:.spec.containers[*].resources.requests.amd\.com/gpu,NODE:.spec.nodeName' | grep -v '<none>'
```

### Troubleshooting

#### Problem: qwen2-5-7b startet nicht (Pending)
**Symptom**: Pod bleibt in `Pending` Status

**Ursache**: GPU ist blockiert (ComfyUI oder anderes Model läuft)

**Lösung**:
```bash
# Check wer GPU nutzt
kubectl get pods -n kubeai-system -o wide | grep codeai-fluxibriserver

# ComfyUI scale down (falls läuft)
kubectl scale deployment -n kubeai-system comfyui --replicas=0

# Warten 30s für GPU Freigabe
sleep 30

# qwen2-5-7b sollte jetzt starten
kubectl get pods -n kubeai-system | grep qwen2-5-7b
```

#### Problem: ComfyUI startet nicht (Insufficient amd.com/gpu)
**Symptom**: Pod stuck in `Pending`, Event: `0/4 nodes are available: 1 Insufficient amd.com/gpu`

**Ursache**: LLM Model nutzt GPU

**Lösung**:
```bash
# Check welches Model läuft
kubectl get pods -n kubeai-system | grep model-

# Option A: Warte bis LLM Model idle (auto scale-down nach 10min)
# Option B: Force scale-down (NICHT empfohlen während Nutzung!)
# kubectl scale deployment -n kubeai-system model-qwen2-5-coder-7b --replicas=0
```

#### Problem: Beide (LLM + ComfyUI) sollen gleichzeitig laufen
**Symptom**: User braucht beide gleichzeitig

**Lösung**: **NICHT MÖGLICH** mit 1x GPU (20GB VRAM)
- **Workaround**: Jetson Orin für SDXL Lightning nutzen (experimentell)
- **Empfehlung**: Time-Sharing (ComfyUI nur bei Bedarf starten)

---

## 4. Best Practices

### Für OpenWebUI/n8n Nutzer

1. **Nutze qwen2-5-7b als Default** (immer ready, schnell)
2. **Wechsle zu qwen2-5-coder-7b** nur für Code-Tasks
3. **Nutze qwen2-5-14b** nur wenn Quality kritisch ist (längere Wartezeit)
4. **Vermeide Model-Wechsel** während aktiver Sessions (cached performance)

### Für ComfyUI Nutzer

1. **Starte ComfyUI nur bei Bedarf** (scale-up manuell)
2. **Nutze SDXL Lightning für Iterationen** (4-8 steps, schnell)
3. **Nutze SDXL 1.0 für Finals** (30+15 steps, high quality)
4. **Stoppe ComfyUI nach Nutzung** (GPU freigeben für LLMs)

### Für Cluster Operators

1. **Monitor GPU Utilization**: `kubectl top node codeai-fluxibriserver`
2. **Check Pending Pods**: `kubectl get pods -A | grep Pending`
3. **Force cleanup** (Emergency):
   ```bash
   kubectl delete pods -n kubeai-system --field-selector=status.phase=Failed
   kubectl scale deployment -n kubeai-system comfyui --replicas=0
   ```

---

## 5. Automation (Roadmap - Phase 3)

### Geplante Features

**KEDA Autoscaling für ComfyUI**:
- Automatisches scale-up bei HTTP request zu ComfyUI Ingress
- Automatisches scale-down nach 10min idle
- GPU wird automatisch zwischen LLMs und ComfyUI geteilt

**Priority-based GPU Scheduling**:
- LLM Models haben Priority 100 (High)
- ComfyUI hat Priority 50 (Low)
- Bei Konflikt: LLM Models gewinnen

**Preemption** (Kubernetes Native):
- ComfyUI kann von LLM Model "preempted" werden
- ComfyUI startet neu sobald GPU frei

---

## 6. Quick Reference

### Commands Cheat Sheet

```bash
# === LLM Models ===
# List deployed models
kubectl get models -n kubeai-system

# Check model status
kubectl get pods -n kubeai-system | grep model-

# View model logs
kubectl logs -n kubeai-system deployment/model-qwen2-5-7b

# === ComfyUI ===
# Start ComfyUI
kubectl scale deployment -n kubeai-system comfyui --replicas=1

# Stop ComfyUI
kubectl scale deployment -n kubeai-system comfyui --replicas=0

# Check ComfyUI status
kubectl get deployment -n kubeai-system comfyui

# Port-forward ComfyUI
kubectl port-forward -n kubeai-system svc/comfyui 8188:8188

# === GPU Status ===
# Check GPU availability
kubectl describe node codeai-fluxibriserver | grep -A5 "Allocated resources"

# Check which pod uses GPU
kubectl get pods -n kubeai-system -o=json | jq '.items[] | select(.spec.containers[].resources.requests."amd.com/gpu" != null) | .metadata.name'
```

---

## Support

**Issues**: Siehe `docs/general/KUBEAI_MODEL_STRATEGY_2025-11-13.md` für detaillierte Strategie

**Emergency Rollback**:
```bash
# Restore alte Konfiguration
kubectl apply -f /home/codeai/fluxibri_core/backups/kubeai-models-backup-2025-11-13-pre-cleanup.yaml

# Restore ComfyUI
kubectl apply -f /tmp/comfyui-deployment-backup.yaml
```

---

**Last Updated**: 2025-11-13 (Phase 2)
**Version**: 1.0
