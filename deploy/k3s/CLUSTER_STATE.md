# Cluster State (Stand: Januar 2026)

Diese Datei dokumentiert die aktuelle Cluster-Konfiguration des Fluxibri K3s-Clusters.

## Quick Status Check

```bash
kubectl get nodes -o wide
kubectl top nodes
kubectl get pods -n llama-box-system
```

## Cluster Nodes

| Role | Hostname | Architecture | GPU/Beschleuniger | Status |
|------|----------|--------------|-------------------|--------|
| Control Plane | raspillm8850 | ARM64 | - | Ready |
| GPU Worker | codeai | AMD64 | AMD RX 7900 XTX (ROCm) | Ready |
| GPU Worker | codeaijetson-desktop | ARM64 | NVIDIA Jetson Orin (CUDA) | Ready |
| Worker | codeai-fluxibriserver | AMD64 | - | Ready |
| Worker | codeai-esprimo-q958 | AMD64 | - | Ready |
| Worker | codeai-worker-amd64 | AMD64 | - | Ready |
| Worker | codeai-thinkpad-t14s-gen-6 | ARM64 | Snapdragon X Elite | Ready |
| Worker | pi-worker-1 | ARM64 | - | Ready |

**Hinweis:** IPs nicht hardcoden - siehe CLUSTER_STATE.md fuer aktuelle Werte.

## Storage

- **codeai Node:** `/var/lib/rancher/k3s/storage` -> `/mnt/local-ssd1/k3s-storage` (2TB SSD)
- **StorageClass:** `local-path` (automatische PV-Provisioning)

## LLM Inference Stack

**Aktuelle Architektur (Januar 2026):** llama.cpp (migriert von EXO)

- **llama-box-server** (Deployment) - OpenAI-kompatible API
- **llama-box-worker** (DaemonSet) - RPC Worker auf GPU-Nodes
- **Namespace:** `llama-box-system`

```bash
# Status pruefen
kubectl get pods -n llama-box-system -o wide

# Logs anzeigen
kubectl logs -n llama-box-system -l app=llama-box-server

# API testen
curl http://llama-box-server.llama-box-system.svc.cluster.local:8080/health
```

**Bekannte Einschraenkungen:**
- ARM64-Bug in llama.cpp (Issue #13891) - temporaer nodeSelector auf amd64
- Betrifft: codeaijetson-desktop, pi-worker-1, raspillm8850, codeai-thinkpad-t14s-gen-6

Siehe `deploy/k3s/llama-box/MIGRATION.md` fuer vollstaendige Details.

## Configuration

Siehe `config-global.yaml.example` fuer Cluster-Konfigurationsvorlage.

## Health Checks

```bash
# Alle Nodes pruefen
make cluster-doctor

# Spezifische Services pruefen
kubectl get pods -A | grep -v Running

# LLM Inference pruefen
kubectl get pods -n llama-box-system
```
