---
title: "Fluxibri Cluster Audit (archived 2025-12-15)"
summary: "Archived cluster audit - 15. Dezember 2025"
updated: 2026-01-09
archived: true
---

# Fluxibri Cluster Audit - 15. Dezember 2025 (Archived)

This file is an archived snapshot of the cluster audit performed on 2025-12-15. It is retained for historical reference and troubleshooting; archived files may contain outdated links and references.

## 1. Node Inventar

| Node                             | IP            | Status     | CPU | RAM  | GPU                    | Arch  | Rolle               |
| -------------------------------- | ------------- | ---------- | --- | ---- | ---------------------- | ----- | ------------------- |
| **raspillm8850**                 | 192.168.1.12  | ✅ Ready    | 4   | 16GB | -                      | arm64 | **Control Plane**   |
| **pi-worker-1**                  | 192.168.1.17  | ✅ Ready    | 4   | 16GB | -                      | arm64 | Worker              |
| **codeaijetson-desktop**         | 192.168.1.15  | ✅ Ready    | 6   | 8GB  | Jetson (8GB)           | arm64 | Worker (Jetson)     |
| **matthias-thinkpad-t14s-gen-6** | 192.168.1.238 | ✅ Ready    | 12  | 32GB | Adreno X1-85           | arm64 | Worker (Snapdragon) |
| **codeai-worker-amd64**          | 192.168.1.37  | ✅ Ready    | 4   | 16GB | AMD RX 7900 XTX (24GB) | amd64 | Worker (GPU)        |
| **codeai-fluxibriserver**        | 192.168.1.16  | ❌ NotReady | 8   | 48GB | AMD GPU                | amd64 | Worker (OFFLINE)    |

### Gesamt-Ressourcen (ohne codeai-fluxibriserver)
- **CPU**: 30 Cores
- **RAM**: 88 GB
- **GPU**: 1x Jetson (8GB), 1x AMD RX 7900 XTX (24GB), 1x Adreno X1-85
- **Storage**: ~2.5TB (verteilt)

## 2. Kritische Probleme

### 🔴 Problem 1: Node `codeai-fluxibriserver` ist NotReady
Viele Services sind an diese Node gepinnt und können nicht starten:

| Service            | Namespace     | Problem                                     |
| ------------------ | ------------- | ------------------------------------------- |
| **traefik**        | kube-system   | ❌ Pending - Ingress Controller ausgefallen! |
| **searxng**        | default       | ❌ Pending                                   |
| **minio**          | kubeai-system | ❌ Pending - Model Storage offline!          |
| **depth-anything** | kubeai-system | ❌ Pending                                   |
| **registry**       | registry      | ❌ Pending - Docker Registry offline!        |
| **montage-ai-web** | montage-ai    | ❌ Pending                                   |
| **grafana**        | monitoring    | ❌ Pending                                   |

### 🔴 Problem 2: Terminating Pods (seit 12+ Tagen stuck)
```
default/searxng-5d78b8c84b-l2d24         Terminating 23d
kube-system/traefik-6f967f9bc6-qfqsf     Terminating 12d
kubeai-system/minio-6896c6b855-n4szz     Terminating 21d
monitoring/grafana-54b5c749b8-9njsd      Terminating 23d
monitoring/prometheus-stack-prometheus-0  Terminating 23d
registry/registry-8554867db8-z6fzt       Terminating 12d
```

### 🟡 Problem 3: Falsche Node Selectors
Services sind unnötig an spezifische Nodes gepinnt:
- `traefik` → `codeai-fluxibriserver` (sollte auf Control Plane laufen)
- `minio` → `codeai-fluxibriserver` (braucht nur Storage, nicht GPU)
- `registry` → `codeai-fluxibriserver` (kann überall laufen)
- `depth-anything` → `codeai-fluxibriserver` (braucht GPU, aber nicht diese)

## 3. Service-Kategorisierung

### 🟢 Kern-Infrastruktur (MUSS laufen)
| Service                | Aktuell                 | Empfehlung                     | Ressourcen     |
| ---------------------- | ----------------------- | ------------------------------ | -------------- |
| traefik                | ❌ codeai-fluxibriserver | ➡️ raspillm8850 (Control Plane) | 100m CPU, 50Mi |
| coredns                | ✅ raspillm8850          | ✅ OK                           | minimal        |
| local-path-provisioner | ✅ raspillm8850          | ✅ OK                           | minimal        |

### 🟢 Datenbank & Storage (MUSS laufen)
| Service      | Aktuell                 | Empfehlung                  | Storage   |
| ------------ | ----------------------- | --------------------------- | --------- |
| minio        | ❌ codeai-fluxibriserver | ➡️ pi-worker-1 oder ThinkPad | 300Gi PVC |
| registry     | ❌ codeai-fluxibriserver | ➡️ raspillm8850              | 50Gi PVC  |
| postgres-n8n | ✅ codeaijetson-desktop  | ✅ OK                        | 5Gi PVC   |

### 🟡 Anwendungen (wichtig)
| Service    | Aktuell       | Empfehlung          | Ressourcen |
| ---------- | ------------- | ------------------- | ---------- |
| open-webui | ✅ läuft       | ✅ OK (raspillm8850) | 5Gi PVC    |
| n8n        | ✅ läuft       | ✅ OK                | 5Gi PVC    |
| grafana    | ❌ Pending     | ➡️ raspillm8850      | 5Gi PVC    |
| prometheus | ❌ Terminating | ➡️ raspillm8850      | 20Gi PVC   |
| searxng    | ❌ Pending     | ➡️ beliebig          | stateless  |
| immich     | ✅ läuft       | ✅ OK                | 50Gi PVC   |
| headscale  | ✅ läuft       | ✅ OK                | 15Gi PVC   |

### 🔵 AI/ML Workloads (GPU-abhängig)
| Service        | Aktuell                | Empfehlung            | GPU Requirement |
| -------------- | ---------------------- | --------------------- | --------------- |
| KubeAI Models  | gestoppt               | ➡️ codeai-worker-amd64 | AMD GPU         |
| depth-anything | ❌ Pending              | ➡️ codeai-worker-amd64 | AMD GPU         |
| comfyui        | ✅ codeaijetson-desktop | ✅ OK                  | Jetson GPU      |
| montage-ai     | ❌ Pending              | ➡️ codeai-worker-amd64 | AMD GPU         |
| immich-ml      | ✅ läuft                | ✅ OK (Axera NPU)      | NPU             |

### 🟣 CI/CD & Dev Tools
| Service      | Aktuell        | Empfehlung |
| ------------ | -------------- | ---------- |
| tekton       | ✅ raspillm8850 | ✅ OK       |
| flux         | ✅ raspillm8850 | ✅ OK       |
| cert-manager | ✅ raspillm8850 | ✅ OK       |

## 4. Node Rollen-Zuweisung (Empfehlung)

### raspillm8850 (Control Plane + Core Services)
```
- Kubernetes Control Plane
- traefik (Ingress)
- coredns
- registry (Docker)
- grafana
- prometheus
- flux, tekton
- open-webui
- n8n
```

### pi-worker-1 (Storage & Light Workloads)
```
- minio (Model Storage)
- searxng
- headscale
```

### matthias-thinkpad-t14s-gen-6 (High CPU + Vulkan)
```
- KubeAI Models (CPU inference: gemma3-4b, etc.)
- Backup für leichte Workloads
- Development/Testing
```

### codeai-worker-amd64 (GPU Workloads)
```
- KubeAI GPU Models (llava-7b, qwen2.5-32b)
- depth-anything
- montage-ai (Video Rendering)
- Schwere AI/ML Workloads
```

## 5. Cleanup-Plan

### Schritt 1: Terminating Pods bereinigen
```bash
# Force delete stuck pods
kubectl delete pod -n default searxng-5d78b8c84b-l2d24 --force --grace-period=0
kubectl delete pod -n kube-system traefik-6f967f9bc6-qfqsf --force --grace-period=0
kubectl delete pod -n kubeai-system minio-6896c6b855-n4szz --force --grace-period=0
kubectl delete pod -n monitoring grafana-54b5c749b8-9njsd --force --grace-period=0
kubectl delete pod -n monitoring prometheus-stack-prometheus-0 --force --grace-period=0
kubectl delete pod -n registry registry-8554867db8-z6fzt --force --grace-period=0
```

### Schritt 2: Node Selectors korrigieren
```bash
# Traefik auf Control Plane verschieben
kubectl patch deployment traefik -n kube-system --type='json' \
  -p='[{"op": "replace", "path": "/spec/template/spec/nodeSelector", "value": {"kubernetes.io/hostname": "raspillm8850"}}]'

# Minio auf pi-worker-1
kubectl patch deployment minio -n kubeai-system --type='json' \
  -p='[{"op": "replace", "path": "/spec/template/spec/nodeSelector", "value": {"kubernetes.io/hostname": "pi-worker-1"}}]'

# Registry auf Control Plane
kubectl patch deployment registry -n registry --type='json' \
  -p='[{"op": "replace", "path": "/spec/template/spec/nodeSelector", "value": {"kubernetes.io/hostname": "raspillm8850"}}]'

# Searxng - Node Selector entfernen
kubectl patch deployment searxng -n default --type='json' \
  -p='[{"op": "remove", "path": "/spec/template/spec/nodeSelector"}]'

# Grafana - Node Selector entfernen oder auf Control Plane
kubectl patch deployment grafana -n monitoring --type='json' \
  -p='[{"op": "replace", "path": "/spec/template/spec/nodeSelector", "value": {"kubernetes.io/hostname": "raspillm8850"}}]'
```

### Schritt 3: codeai-fluxibriserver aus Cluster entfernen (optional)
```bash
# Wenn die Node dauerhaft offline bleibt:
kubectl delete node codeai-fluxibriserver
```

### Schritt 4: ThinkPad als Worker konfigurieren
```bash
# Labels setzen
kubectl label node matthias-thinkpad-t14s-gen-6 \
  node-role.kubernetes.io/worker=true \
  workload-type=cpu-inference \
  gpu.vulkan/enabled=true
```

## 6. PVC/Storage Übersicht

| PVC                 | Namespace     | Size  | Bound to Node         | Status        |
| ------------------- | ------------- | ----- | --------------------- | ------------- |
| shared-models-cache | kubeai-system | 500Gi | NFS                   | ✅ OK          |
| minio-storage       | kubeai-system | 300Gi | codeai-fluxibriserver | ⚠️ Problem     |
| immich-upload       | immich        | 50Gi  | local-path            | ✅ OK          |
| montage-ai-output   | montage-ai    | 100Gi | local-path            | ✅ OK          |
| registry-data       | registry      | 50Gi  | codeai-fluxibriserver | ⚠️ Problem     |
| prometheus-db       | monitoring    | 20Gi  | local-path            | ⚠️ Terminating |
| open-webui          | kubeai-system | 5Gi   | local-path            | ✅ OK          |
| postgres-n8n-pvc    | kubeai-system | 5Gi   | local-path            | ✅ OK          |

## 7. Nächste Schritte

1. [ ] Terminating Pods force-deleten
2. [ ] Traefik auf raspillm8850 verschieben
3. [ ] Minio Storage-Problem lösen (PVC auf anderer Node neu erstellen)
4. [ ] Registry auf Control Plane verschieben
5. [ ] KubeAI Controller wieder starten
6. [ ] Models auf richtige Nodes verteilen
7. [ ] Monitoring (Grafana/Prometheus) reparieren
8. [ ] codeai-fluxibriserver entweder reparieren oder aus Cluster entfernen



---

_For traceability: see `docs/3_reference/ARCHIVE_POLICY.md`._
