---
title: "Next Steps After Hardware Discovery"
summary: "Prioritized action items following hardware architecture validation"
updated: 2025-11-07
---

# Next Steps After Hardware Discovery

**Current Status**: ✅ CPU inference stack operational, GPU misconception resolved

**Node Architecture**:
- Server: `192.168.1.13:6443` (K3s control plane)
- Agent: `codeai-fluxibriserver` (Raspberry Pi 5 + Axera NPU)

---

## 🎯 IMMEDIATE ACTIONS (TODAY)

### 1. Test End-to-End Inference

**Connect to K3s server** (from Pi 5 or laptop):

```bash
# Option A: From server node directly
ssh codeai@192.168.1.13
export KUBECONFIG=/etc/rancher/k3s/k3s.yaml
kubectl get models -n kubeai-system

# Option B: Copy kubeconfig to laptop
scp codeai@192.168.1.13:/etc/rancher/k3s/k3s.yaml ~/.kube/config
# Edit ~/.kube/config: Replace 127.0.0.1 with 192.168.1.13
kubectl get models -n kubeai-system
```

**Test inference API**:

```bash
curl -k https://kubeai.fluxibri.lan/openai/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{
    "model": "llama3-2-3b",
    "messages": [{"role": "user", "content": "Say hello in exactly 5 words."}],
    "stream": false
  }'
```

**Expected**: JSON response with completion in 5-10 seconds

---

### 2. Access Open WebUI

**URL**: https://openwebui.fluxibri.lan

**Setup**:
1. Open browser (ensure DNS resolves `*.fluxibri.lan`)
2. Create first user (becomes admin)
3. Go to Settings → Connections
4. Verify OpenAI API URL: `https://kubeai.fluxibri.lan/openai/v1`
5. Click "Test Connection" - should show available models

**First Chat**:
- Select `llama3-2-3b` model
- Type: "What is 2+2?"
- Verify response within 10 seconds

---

### 3. DNS Troubleshooting (If Needed)

**Issue**: `nslookup kubeai.fluxibri.lan 10.43.0.10` returned NXDOMAIN

**Check CoreDNS**:

```bash
kubectl get pods -n kube-system -l k8s-app=kube-dns
kubectl logs -n kube-system -l k8s-app=kube-dns --tail=50
```

**Check Ingress**:

```bash
kubectl get ingress -A
kubectl describe ingress -n kubeai-system
```

**Manual DNS** (temporary workaround):

```bash
# Add to /etc/hosts on client machine
echo "192.168.1.13 openwebui.fluxibri.lan kubeai.fluxibri.lan grafana.fluxibri.lan searxng.fluxibri.lan" | sudo tee -a /etc/hosts
```

---

## 📊 THIS WEEK

### 1. Performance Baseline

**Create benchmark script**:

```bash
#!/bin/bash
# benchmark_cpu_inference.sh

MODEL="llama3-2-3b"
ENDPOINT="https://kubeai.fluxibri.lan/openai/v1/chat/completions"

echo "Benchmarking $MODEL..."
for i in {1..10}; do
  START=$(date +%s.%N)
  RESPONSE=$(curl -sk $ENDPOINT \
    -H "Content-Type: application/json" \
    -d "{\"model\":\"$MODEL\",\"messages\":[{\"role\":\"user\",\"content\":\"Count to 20.\"}]}")
  END=$(date +%s.%N)
  
  DURATION=$(echo "$END - $START" | bc)
  TOKENS=$(echo "$RESPONSE" | jq -r '.usage.completion_tokens // 0')
  [ "$TOKENS" -gt 0 ] && TOKS_PER_SEC=$(echo "scale=2; $TOKENS / $DURATION" | bc) || TOKS_PER_SEC="N/A"
  
  echo "Request $i: ${DURATION}s, $TOKENS tokens, ${TOKS_PER_SEC} tok/s"
done
```

**Document results** in `CPU_INFERENCE_PERFORMANCE_BASELINE.md`

---

### 2. Remove AMD Device Plugin

**Why**: No AMD GPU hardware, plugin reports false positive

**Commands**:

```bash
kubectl get daemonset -n kube-system | grep amd
kubectl delete daemonset amd-gpu-device-plugin -n kube-system

# Verify GPU resource removed
kubectl describe node codeai-fluxibriserver | grep amd.com/gpu
# Should be empty
```

---

### 3. Configure ARM64 Ollama Backend

**Why**: vLLM optimized for x86, Ollama better for ARM

**Create Ollama resource profile**:

```yaml
apiVersion: kubeai.org/v1
kind: ResourceProfile
metadata:
  name: ollama-arm64-cpu:4
spec:
  imageName: ollama
  cpu: "4"
  memory: "8Gi"
```

**Deploy ARM-optimized model**:

```yaml
apiVersion: kubeai.org/v1
kind: Model
metadata:
  name: qwen2-5-7b-arm64
spec:
  engine: OLlama
  resourceProfile: ollama-arm64-cpu:4
  minReplicas: 0
  maxReplicas: 1
  targetRequests: 50
  url: ollama://qwen2.5:7b-instruct
```

---

## 🚀 NEXT MONTH

### 1. Axera NPU Feasibility Study

**Research Tasks**:

```bash
# Hardware info
lspci -vvv -s 01:00.0 | tee axera_npu_details.txt
dmesg | grep -i axera | tee axera_kernel_log.txt

# Search for SDK
curl https://www.axera-tech.com/en/product/ax650n
github search: "axera ax650n"
github search: "axera npu kubernetes"

# Check for kernel modules
lsmod | grep axera
find /lib/modules/$(uname -r) -name "*axera*"
```

**Document in**: `AXERA_NPU_FEASIBILITY.md`

**Decision criteria**:
- SDK available for Linux ARM64? (YES/NO)
- GGUF model support? (NATIVE/CONVERTIBLE/NO)
- Effort estimate? (<1 week / 1-4 weeks / >1 month)
- Performance gain vs CPU? (2-5x / 5-10x / >10x)

---

### 2. Consider GPU Worker Node

**If Axera NPU is not viable**, evaluate adding dedicated GPU node:

**Hardware Options**:
- NVIDIA RTX 4090 (~$1600, 24GB VRAM, 450W)
- NVIDIA RTX 4070 Ti (~$800, 12GB VRAM, 285W)
- Used RTX 3090 (~$800, 24GB VRAM, 350W)
- Tesla P40 (~$300, 24GB VRAM, 250W, datacenter)

**Architecture**:

```
┌─────────────────┐     ┌─────────────────┐     ┌─────────────────┐
│ Raspberry Pi 5  │────▶│   K3s Cluster   │────▶│  x86 GPU Node   │
│  (Coordinator)  │     │ (192.168.1.13)  │     │ (NVIDIA RTX)    │
│   24/7 5W       │     │   Scheduling    │     │  On-demand      │
└─────────────────┘     └─────────────────┘     └─────────────────┘
```

**Benefits**:
- 10-50x faster inference vs CPU
- Proven technology (CUDA, TensorRT)
- Native KubeAI support
- Can run 70B+ models

---

## 🔄 ONGOING MAINTENANCE

### Weekly Tasks

- [ ] Check model logs for errors: `kubectl logs -n kubeai-system -l app=model`
- [ ] Monitor SSD usage: `df -h /mnt/fluxibri/k3s-storage`
- [ ] Review Open WebUI usage analytics
- [ ] Update models to latest versions
- [ ] Backup Open WebUI database

### Monthly Tasks

- [ ] Review and tune resource limits
- [ ] Profile cold start latencies
- [ ] Test new KubeAI features
- [ ] Update Kubernetes version
- [ ] Security patch review

---

## 📚 REFERENCE DOCUMENTS

- **Hardware Discovery**: `HARDWARE_REALITY_SESSION_SUMMARY.md`
- **Architecture**: `INFERENCE_ARCHITECTURE.md`
- **Deployment**: `DEPLOYMENT_SUCCESS_2025_11_04.md`
- **Config**: `AGENTS.md`, `.github/copilot-instructions.md`

---

## ✅ VALIDATION CHECKLIST

Before moving to next phase, verify:

- [ ] CPU inference returns valid responses
- [ ] Open WebUI accessible and functional
- [ ] DNS resolution working or `/etc/hosts` configured
- [ ] Performance baseline documented
- [ ] AMD device plugin removed (if no AMD GPU)
- [ ] SSD storage migration complete
- [ ] All services healthy: `kubectl get pods -A`

---

**Last Updated**: 2025-11-07 23:40 UTC  
**Next Review**: 2025-11-08 (Test inference stack)
