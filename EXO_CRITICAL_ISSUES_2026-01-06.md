---
title: "Exo Critical Issues & Action Plan"
summary: "Root cause analysis and fix plan for Exo instance creation failures"
updated: 2026-01-06
status: "CRITICAL - Blocking production use"
---

# Exo Critical Issues - January 6, 2026

## Executive Summary

Exo distributed inference is **non-functional** due to:
1. **MLX library missing on ARM64 nodes** (2/7 pods crash immediately)
2. **P2P mesh discovery broken** (only 1 node visible, others isolated)
3. **Instance creation hangs** (placement accepted but instances never start)

**Impact:** Chat completions return 404 "No instance found" - zero throughput.

---

## Root Cause Analysis

### Issue 1: MLX Module Missing (ARM64)

**Affected Nodes:**
- `exo-node-84qfs` (pi-worker-1, 192.168.1.17)
- `exo-node-l6c9h` (esprimo-q958, 192.168.1.157)

**Error:**
```
ModuleNotFoundError: No module named 'mlx'
```

**Cause:** Multi-arch build (`192.168.1.12:5000/exo:3models-20260106`) missing MLX for ARM64.

**Verification:**
```bash
kubectl -n kubeai-system logs exo-node-84qfs --tail=10
# Output: ModuleNotFoundError: No module named 'mlx'
```

### Issue 2: P2P Mesh Not Forming

**Symptoms:**
- Only 1 node ID visible: `12D3KooWKXtAgPiRnErxEjqnGN2QkeQbfim4kCPzmsSjEJG7dYXQ`
- Frequent `NodeTimedOut` events (every 40 seconds)
- No peer discovery logs

**Cause:** 
- UDP port 5678 discovery failing (hostNetwork=true but firewall/routing issue?)
- Pods crashing on 2/7 nodes reduces mesh size
- Nodes can't find each other despite hostNetwork=true

**Verification:**
```bash
# /state endpoint shows only 1 node; /events shows NodeTimedOut repeatedly
kubectl -n kubeai-system run exo-curl --rm -i --image=curlimages/curl:8.10.1 \
  --command -- curl -sS http://exo-api.kubeai-system/state | grep nodeId
```

### Issue 3: Instance Creation Hangs

**Flow:**
1. POST `/place_instance` → HTTP 200 "Command received"
2. POST `/instance` → HTTP 200 "Command received"
3. Chat `/v1/chat/completions` → **HTTP 404** "No instance found"

**Cause:** 
- Without P2P mesh, scheduler can't place instances
- Single-node clusters should fall back to local instances, but don't
- `instanceId` created but never transitions to "Ready"

**Verification:**
```bash
# TaskCreated events show taskStatus: "Pending" indefinitely
curl -sS http://exo-api.kubeai-system/events | grep TaskCreated | tail -3
```

---

## Action Plan (Priority Order)

### Phase 1: Stabilize Cluster (Immediate - 1 hour)

**1.1 Cordon broken ARM64 nodes**
```bash
kubectl cordon pi-worker-1 codeai-esprimo-q958
kubectl -n kubeai-system delete pod exo-node-84qfs exo-node-l6c9h
```

**1.2 Verify remaining 5 nodes**
- 3 AMD64: codeai-fluxibriserver, codeai-thinkpad-t14s-gen-6, codeai-worker-amd64
- 1 Jetson: codeaijetson-desktop
- 1 RPi5: raspillm8850

**1.3 Test P2P discovery**
```bash
# Check if 5 nodes see each other
curl http://exo-api.kubeai-system/state | jq '.nodes | length'
# Expected: 5 nodes
```

### Phase 2: Fix ARM64 Build (2-4 hours)

**2.1 Rebuild with MLX for ARM64**
```dockerfile
# Dockerfile.exo-cached
RUN if [ "$TARGETARCH" = "arm64" ]; then \
      pip install --no-cache-dir mlx mlx-lm; \
    fi
```

**2.2 Verify ARM64 image**
```bash
docker buildx build --platform linux/arm64 \
  -t 192.168.1.12:5000/exo:test-arm64 \
  -f Dockerfile.exo-cached --push .

# Test on RPi5
kubectl run test-mlx --image=192.168.1.12:5000/exo:test-arm64 \
  --restart=Never --command -- python3 -c "import mlx; print('MLX OK')"
```

**2.3 Deploy fixed image**
```bash
kubectl set image daemonset/exo-node exo=192.168.1.12:5000/exo:fixed-20260106 -n kubeai-system
```

### Phase 3: Debug P2P Discovery (4-8 hours)

**3.1 Enable discovery debug logs**
```yaml
# exo.yaml
env:
- name: RUST_LOG
  value: "info,exo::discovery=debug"
```

**3.2 Test UDP connectivity**
```bash
# From one node to another
nc -u -v 192.168.1.17 5678
# Expect: Connection to 192.168.1.17 5678 port [udp/*] succeeded!
```

**3.3 Check firewall rules**
```bash
# On each node
sudo ufw status
sudo iptables -L -n | grep 5678
```

### Phase 4: Implement Single-Node Fallback (8-12 hours)

**4.1 Patch Exo to use local instances when mesh fails**
- Fork Exo repo
- Modify scheduler to create local MlxRing instances if no peers found
- Build patched image

**4.2 Test single-node mode**
```bash
# Scale to 1 pod
kubectl scale daemonset exo-node --replicas=0 -n kubeai-system
kubectl -n kubeai-system run exo-single --image=192.168.1.12:5000/exo:patched \
  --restart=Never -- exo --api-port 52415

# Test chat
curl -X POST http://exo-single:52415/v1/chat/completions \
  -d '{"model":"llama-3.2-1b","messages":[{"role":"user","content":"test"}]}'
```

---

## Workarounds (Until Fixed)

### Option A: Use Single-Pod Deployment

```bash
# Delete DaemonSet
kubectl delete daemonset exo-node -n kubeai-system

# Deploy single Deployment
kubectl apply -f - <<EOF
apiVersion: apps/v1
kind: Deployment
metadata:
  name: exo-single
  namespace: kubeai-system
spec:
  replicas: 1
  selector:
    matchLabels:
      app: exo
  template:
    metadata:
      labels:
        app: exo
    spec:
      nodeSelector:
        kubernetes.io/hostname: codeai-fluxibriserver
      containers:
      - name: exo
        image: 192.168.1.12:5000/exo:3models-20260106
        command: ["exo"]
        args: ["--api-port", "52415"]
        # ... (same env, volumes, ports as DaemonSet)
EOF
```

### Option B: Fall Back to Ollama

```bash
kubectl apply -k deploy/k3s/ollama/
# Use Ollama API until Exo is fixed
```

---

## Testing Checklist

- [ ] MLX imports on ARM64 pods
- [ ] 7/7 pods Running and Ready
- [ ] /state shows 7 nodes
- [ ] /events shows no NodeTimedOut
- [ ] POST /place_instance creates instance
- [ ] Chat /v1/chat/completions returns 200
- [ ] Prewarm Job completes successfully
- [ ] Smoke test passes: `bash scripts/exo-smoke.sh`

---

## References

- Exo GitHub: https://github.com/exo-explore/exo
- MLX Install: https://ml-explore.github.io/mlx/build/html/install.html
- P2P Discovery: exo/networking/libp2p_node.py (UDP multicast on port 5678)
- Instance Placement: exo/api/chatgpt_api.py (`/v1/chat/completions` → scheduler → instances)

---

**Last Updated:** 2026-01-06 20:53 UTC  
**Status:** BLOCKED - Requires immediate intervention
