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
| Control Plane | raspillm8850 | ARM64 | - | Ready |
| GPU Worker | codeai-fluxibriserver | AMD64 | AMD RX 7900 XTX (ROCm) | Ready |
| GPU Worker | codeaijetson-desktop | ARM64 | NVIDIA Jetson Orin (CUDA) | Ready |
| Worker | codeai | AMD64 | - | Ready |
| Worker | codeai-esprimo-q958 | AMD64 | - | Ready |
| Worker | codeai-worker-amd64 | AMD64 | - | Ready |
| Worker | codeai-thinkpad-t14s-gen-6 | ARM64 | Snapdragon X Elite | Ready |
| Worker | pi-worker-1 | ARM64 | - | NotReady |

**Note:** Do not hardcode IPs - use `kubectl get nodes -o wide` for current values.

## Storage

- **codeai Node:** `/var/lib/rancher/k3s/storage` -> `/mnt/local-ssd1/k3s-storage` (2TB SSD)
- **StorageClass:** `local-path` (automatic PV provisioning)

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

# Test API (any worker)
curl -X POST http://192.168.1.16:50051/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{"model":"qwen","messages":[{"role":"user","content":"Hello"}]}'
```

### Known Issues

1. **Qualcomm Snapdragon X Elite:** Assertion error in GGUF parsing (investigating upstream fix)
2. **pi-worker-1:** Node offline (hardware issue)

See `deploy/k3s/llama-box/MIGRATION.md` for complete details.

## Private Registry

- **ClusterIP:** `10.43.173.243:5000`
- **NodePort:** `<node-ip>:30500`
- **Protocol:** HTTP (insecure)

```bash
# List images
curl http://10.43.173.243:5000/v2/_catalog | jq

# Check llama-cpp tags
curl http://10.43.173.243:5000/v2/llama-cpp/tags/list | jq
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
