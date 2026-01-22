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
| Control Plane | raspillm8850 | ARM64 | - | Ready (192.168.1.12) |
| GPU Worker | codeai-fluxibriserver | AMD64 | AMD RX 7900 XTX (ROCm) | Ready (192.168.1.16) |
| GPU Worker | codeaijetson-desktop | ARM64 | NVIDIA Jetson Orin (CUDA) | Ready (192.168.1.15) |
| Worker | codeai | AMD64 | - | Ready (192.168.1.240) |
| Worker | codeai-esprimo-q958 | AMD64 | - | Ready (192.168.1.157) |
| Worker | codeai-worker-amd64 | AMD64 | - | Ready (192.168.1.37) |
| Worker | codeai-thinkpad-t14s-gen-6 | ARM64 | Snapdragon X Elite | Ready (192.168.1.237) |
| Worker | pi-worker-1 | ARM64 | - | Ready (192.168.1.219) |

**Note:** Do not hardcode IPs - use `kubectl get nodes -o wide` for current values.

## Core Infrastructure

### DNS (dnsmasq)
- **Wildcard:** `*.fluxibri.lan` resolves to `192.168.1.12`
- **Service:** `dnsmasq` in `kube-system`
- **External Access:** NodePort `30053` (TCP/UDP)
- **Internal:** Integrated with CoreDNS via custom forwarders.

### Private Registry
- **Local IP:** `192.168.1.12:30500` (NodePort)
- **Cluster DNS:** `registry.registry.svc.cluster.local:5000`
- **Images Mirrored:** `python:3.10-slim-bookworm`, `alpine:latest` (arm64).
- **Status:** Operational.

## Storage
- **Default SC:** `local-path`
- **Quota (montage-ai):** 1.5TiB / 16 PVCs (Ready for distributed rollout)
- **codeai Node:** `/var/lib/rancher/k3s/storage` -> `/mnt/local-ssd1/k3s-storage` (2TB SSD)

## LLM Inference Stack

**Status: PRODUCTION** - 7 of 8 worker nodes operational

### Architecture

- **llama-box-server** (Deployment) - OpenAI-compatible API coordinator
- **llama-box-worker** (DaemonSet) - Independent inference servers on each node
- **Namespace:** `llama-box-system`

### Worker Status

| Node | Architecture | Inference | Status |
|------|--------------|-----------|--------|
| codeai-fluxibriserver | AMD64 | ~108 tok/s | Running |
| codeai-worker-amd64 | AMD64 | ~108 tok/s | Running |
| codeai-esprimo-q958 | AMD64 | ~100 tok/s | Running |
| codeai | AMD64 | ~100 tok/s | Running |
| codeaijetson-desktop | ARM64 | ~37 tok/s | Running |
| raspillm8850 | ARM64 | ~30 tok/s | Running |
| codeai-thinkpad-t14s-gen-6 | ARM64 | - | Known Issue |

### Quick Access

```bash
# Check status
kubectl get pods -n llama-box-system -o wide

# View logs
kubectl logs -n llama-box-system -l app=llama-box

# Get LLM API endpoint
LLAMA_API=$(kubectl get svc -n llama-box-system llama-rpc-api \
  -o jsonpath='{.spec.clusterIP}'):8080

# Test API
curl -X POST http://${LLAMA_API}/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{"model":"qwen","messages":[{"role":"user","content":"Hello"}]}'

# Or access via NodePort from external machine
# Get node IP: kubectl get nodes -o wide | grep <node-name>
# LLAMA_NODEPORT=$(kubectl get svc -n llama-box-system llama-rpc-api \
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
