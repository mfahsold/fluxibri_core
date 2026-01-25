# Cluster State (January 2026)

This file documents the current configuration of the Fluxibri K3s cluster.

## Quick Status Check

```bash
kubectl get nodes -o wide
kubectl top nodes
kubectl get pods -n llama-box-system
```

## Cluster Nodes

| Role | Hostname | Architecture | GPU/Accelerator | Status |
|------|----------|--------------|-----------------|--------|
| Control Plane | control-plane | ARM64 | - | Ready (<CONTROL_PLANE_IP>) |
| GPU Worker | gpu-worker-amd | AMD64 | AMD RX 7900 XTX (ROCm) | Ready (<GPU_AMD_IP>) |
| GPU Worker | jetson-worker | ARM64 | NVIDIA Jetson Orin (CUDA) | Ready (<IP>) |
| Worker | cpu-worker | AMD64 | - | Ready (<WORKER_240_IP>) |
| Worker | cpu-worker-1 | AMD64 | - | Ready (<WORKER_157_IP>) |
| Worker | worker-amd64 | AMD64 | - | Ready (<WORKER_37_IP>) |
| Worker | laptop-worker | ARM64 | Snapdragon X Elite | Ready (<WORKER_237_IP>) |
| Worker | pi-worker-1 | ARM64 | - | Ready (<WORKER_219_IP>) |

**Note:** Do not hardcode IPs - use `kubectl get nodes -o wide` for current values.

## Core Infrastructure

### DNS (dnsmasq)
- **Wildcard:** `*.fluxibri.lan` resolves to `<CONTROL_PLANE_IP>`
- **Service:** `dnsmasq` in `kube-system`
- **External Access:** NodePort `30053` (TCP/UDP)
- **Internal:** Integrated with CoreDNS via custom forwarders.

### Private Registry
- **Local IP:** `<CONTROL_PLANE_IP>:30500` (NodePort)
- **Cluster DNS:** `registry.registry.svc.cluster.local:5000`
- **Images Mirrored:** `python:3.10-slim-bookworm`, `alpine:latest` (arm64).
- **Status:** Operational.

## Storage
- **Default SC:** `local-path`
- **cpu-worker Node:** `/var/lib/rancher/k3s/storage` -> `/mnt/local-ssd1/k3s-storage` (2TB SSD)

## LLM Inference Stack

**Status: PRODUCTION** - 7 of 8 worker nodes operational

### Architecture

- **llama-box-server** (Deployment) - OpenAI-compatible API coordinator
- **llama-box-worker** (DaemonSet) - Independent inference servers on each node
- **Namespace:** `llama-box-system`

### Worker Status

| Node | Architecture | Inference | Status |
|------|--------------|-----------|--------|
| gpu-worker-amd | AMD64 | ~108 tok/s | Running |
| worker-amd64 | AMD64 | ~108 tok/s | Running |
| cpu-worker-1 | AMD64 | ~100 tok/s | Running |
| cpu-worker | AMD64 | ~100 tok/s | Running |
| jetson-worker | ARM64 | ~37 tok/s | Running |
| control-plane | ARM64 | ~30 tok/s | Running |
| laptop-worker | ARM64 | - | Known Issue |

### Quick Access

```bash
# Check status
kubectl get pods -n llama-box-system -o wide

# View logs
kubectl logs -n llama-box-system -l app=llama-box

# Get LLM API endpoint (Distributed reasoning tier)
LLAMA_API=$(kubectl get svc -n llama-box-system llama-box-api-distributed \
  -o jsonpath='{.spec.clusterIP}'):8080

# Test API
curl -X POST http://${LLAMA_API}/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{"model":"<model-id>","messages":[{"role":"user","content":"Hello"}]}'

# Or access via NodePort from external machine
# Get node IP: kubectl get nodes -o wide | grep <node-name>
# LLAMA_NODEPORT=$(kubectl get svc -n llama-box-system llama-box-api-distributed \
#   -o jsonpath='{.spec.ports[0].nodePort}')
# curl http://<node-ip>:${LLAMA_NODEPORT}/health
```

### Known Issues

1. **Qualcomm Snapdragon X Elite:** Assertion error in GGUF parsing (investigating upstream fix)
2. **pi-worker-1:** Node offline (hardware issue)

See `deploy/k3s/llama-box/MIGRATION.md` for complete details.

## Private Registry

- **DNS Name:** `registry.registry.svc.cluster.local:5000`
- **ClusterIP:** Get via: `kubectl get svc -n registry registry`
- **NodePort:** `<node-ip>:30500` (see `kubectl get svc -n registry registry`)
- **Protocol:** HTTP (insecure)

```bash
# Get current registry IP
REGISTRY_IP=$(kubectl get svc -n registry registry \
  -o jsonpath='{.spec.clusterIP}')

# List images
curl http://${REGISTRY_IP}:5000/v2/_catalog | jq

# Check available images
curl http://${REGISTRY_IP}:5000/v2/_catalog | jq '.repositories[]'

# Check specific image tags
IMAGE=llama-cpp
curl http://${REGISTRY_IP}:5000/v2/${IMAGE}/tags/list | jq
```

## Health Checks

```bash
# Check all nodes
make cluster-doctor

# Check specific services
kubectl get pods -A | grep -v Running

# Check LLM inference
kubectl get pods -n llama-box-system -o wide
```

## Configuration

See `config-global.yaml.example` for cluster configuration template.

---

*Last updated: 2026-01-19*
