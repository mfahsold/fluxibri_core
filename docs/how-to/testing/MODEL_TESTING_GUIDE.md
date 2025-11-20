---
title: "Open WebUI Model Testing Guide"
summary: Instructions for testing all 8 AI models through the web interface
updated: 2025-01-19
---

# Open WebUI Model Testing Guide

## Access

**URL:** https://openwebui.fluxibri.lan

**Initial Setup:**
1. Open https://openwebui.fluxibri.lan in your browser
2. Create an admin account (first user gets admin rights)
3. ENABLE_SIGNUP=true allows account creation

## Available Models (8 Total)

### GPU Models (AMD RX7900 - Shared Ollama Instance)
- **qwen2-5-7b** - General purpose (4.7 GB) ✅ LOADED
- **qwen2-5-coder-14b-instruct** - Coding tasks (9 GB) ⏳ DOWNLOADING (interrupted at 38%)

**Note:** These models share the GPU via open-webui-ollama service. Ollama automatically swaps models on demand.

### CPU Models (Raspberry Pi 5)
- **qwen2-5-3b-instruct** - Lightweight general purpose (1.9 GB) ✅ LOADED

### Jetson Nano Models
- **qwen2-5-1.5b-instruct** - Ultra-lightweight ⚠️ WRONG MODEL LOADED (has 3b instead)

### NPU Models (Axera AX650N - Scale-to-Zero)
- **qwen3-axera-0-6b** - Axera NPU accelerated
- **qwen3-axera-1-7b** - Axera NPU accelerated

### Additional Models (Not Yet Tested)
- **qwen2-5-14b-instruct** - Large general purpose
- **qwen2-5-coder-7b** - Coding tasks (smaller)

## Testing Procedure

### Browser Testing (Recommended)

1. **Access Open WebUI:**
   ```
   https://openwebui.fluxibri.lan
   ```

2. **Select Model:**
   - Look for model dropdown in chat interface
   - All 8 models should appear in the list

3. **Test Each Model:**
   - Select model from dropdown
   - Send test message: "Erkläre in einem Satz, was du bist."
   - Verify German language response

4. **Test GPU Switching:**
   - Test qwen2-5-7b first (should respond immediately)
   - Then test qwen2-5-coder-14b-instruct (once download complete)
   - Verify Ollama swaps models automatically

### Command-Line Testing (Alternative)

**Note:** Models with autoscalingDisabled=true don't create pods, so KubeAI API gateway can't route requests. Must test via direct Ollama API.

#### GPU Models (via open-webui-ollama)
```bash
kubectl port-forward -n kubeai-system svc/open-webui-ollama 11434:11434 &
sleep 3
curl -X POST http://localhost:11434/api/generate \
  -H "Content-Type: application/json" \
  -d '{"model":"qwen2.5:7b","prompt":"Sage Hallo auf Deutsch.","stream":false}'
pkill -f "port-forward.*ollama"
```

#### Pi5 Model (via qwen25-3b-pi5)
```bash
kubectl port-forward -n kubeai-system svc/qwen25-3b-pi5 11435:11434 &
sleep 3
curl -X POST http://localhost:11435/api/generate \
  -H "Content-Type: application/json" \
  -d '{"model":"qwen2.5:3b-instruct-q4_K_M","prompt":"Sage Hallo auf Deutsch.","stream":false}'
pkill -f "port-forward.*qwen25-3b"
```

#### Jetson Model (via qwen25-15b-jetson)
```bash
kubectl port-forward -n kubeai-system svc/qwen25-15b-jetson 11436:11434 &
sleep 3
curl -X POST http://localhost:11436/api/generate \
  -H "Content-Type: application/json" \
  -d '{"model":"qwen2.5:3b-instruct-q4_K_M","prompt":"Sage Hallo auf Deutsch.","stream":false}'
pkill -f "port-forward.*jetson"
```

## Current Issues

### Jetson Wrong Model
**Problem:** Jetson has qwen2.5:3b-instruct (1.9 GB) instead of qwen2.5:1.5b-instruct

**Fix:**
```bash
kubectl exec -n kubeai-system deploy/qwen25-15b-jetson -- ollama rm qwen2.5:3b-instruct-q4_K_M
kubectl exec -n kubeai-system deploy/qwen25-15b-jetson -- ollama pull qwen2.5:1.5b-instruct-q4_K_M
kubectl patch model qwen2-5-1.5b-instruct --type=merge -p \
  '{"spec":{"url":"ollama://qwen25-15b-jetson.kubeai-system.svc.cluster.local:11434/qwen2.5:1.5b-instruct-q4_K_M"}}'
```

### Incomplete Download
**Problem:** qwen2.5-coder:14b-instruct download interrupted at 38%

**Restart Download:**
```bash
kubectl exec -n kubeai-system deploy/open-webui-ollama -- \
  ollama pull qwen2.5-coder:14b-instruct-q4_K_M
```

## Model Configuration Details

All models configured with:
- `autoscalingDisabled: true` - No individual pods created
- External Ollama services for inference
- GPU sharing via central open-webui-ollama instance

**GPU Models:**
```yaml
spec:
  engine: OLlama
  url: ollama://open-webui-ollama.kubeai-system.svc.cluster.local:11434/qwen2.5:7b
  resourceProfile: amd-gpu-rx7900:1
  minReplicas: 0
  maxReplicas: 1
```

**CPU Models:**
```yaml
spec:
  engine: OLlama
  url: ollama://qwen25-3b-pi5.kubeai-system.svc.cluster.local:11434/qwen2.5:3b-instruct-q4_K_M
  resourceProfile: pi5-cpu:1
```

## Troubleshooting

### Models Not Appearing in Open WebUI

**Check KubeAI API:**
```bash
kubectl exec -n kubeai-system deploy/open-webui -- \
  curl -s http://kubeai.kubeai-system.svc.cluster.local/openai/v1/models
```

Should list all 8 models.

### Model Not Responding

**Check Ollama Service:**
```bash
# GPU models
kubectl exec -n kubeai-system deploy/open-webui-ollama -- ollama list

# Pi5 models
kubectl exec -n kubeai-system deploy/qwen25-3b-pi5 -- ollama list

# Jetson models
kubectl exec -n kubeai-system deploy/qwen25-15b-jetson -- ollama list
```

### GPU Out of Memory

**Check loaded models:**
```bash
kubectl exec -n kubeai-system deploy/open-webui-ollama -- ollama list
```

Ollama should automatically unload previous model when loading new one.

## Web Search Integration (Optional)

SearXNG already deployed at: https://searxng.fluxibri.lan

**Enable in Open WebUI:**
```bash
kubectl set env deployment/open-webui -n kubeai-system \
  ENABLE_RAG_WEB_SEARCH=true \
  RAG_WEB_SEARCH_ENGINE=searxng \
  SEARXNG_QUERY_URL="http://searxng.kubeai-system.svc.cluster.local:8080/search?q=<query>"
```

## Success Criteria

✅ All 8 models visible in Open WebUI dropdown
✅ qwen2-5-7b responds to test queries
✅ GPU models swap automatically (7b ↔ 14b-coder)
✅ Pi5 model responds (qwen2-5-3b-instruct)
✅ Jetson model responds (after fixing to 1.5b)
✅ NPU models respond (qwen3-axera variants)
✅ Web search integration working (optional)

## Next Steps

1. **Complete qwen2.5-coder:14b download** (~40 minutes remaining from 38%)
2. **Test in browser** - https://openwebui.fluxibri.lan
3. **Fix Jetson model** - Replace 3b with 1.5b
4. **Test GPU switching** - Verify automatic model swapping
5. **Enable web search** - Optional SearXNG integration
6. **Document results** - Update this guide with test outcomes

## Streaming & Long Generation Testing

If you need to evaluate long completions (e.g., 800-2000 word outputs) or confirm streaming behavior:

1. Use streaming mode to avoid single-request proxy timeouts. The scripts below run from the Open WebUI pod so they hit KubeAI internally.

   - Streaming test (recommended):

     ```bash
     # From your workstation (executes inside open-webui pod)
     scripts/ops/verify_raptor_mini_kubeai_stream.sh --stream
     ```

   - Non-streaming test with an increased timeout: (use only if you need a single-blocking response)

     ```bash
     # 5 minute timeout for large responses
     TIMEOUT=300 scripts/ops/verify_raptor_mini_kubeai.sh
     ```

2. If the streaming test emits many `data:` events quickly but the final output is slower, consider increasing the model resource profile to a larger profile (e.g., `pi5-cpu` or `cpu-medium`) or increase the `minReplicas`/`maxReplicas` to add computing parallelism. For `raptor-mini` we've set `resourceProfile: pi5-cpu` and `maxReplicas: 2` to improve throughput.

3. If requests still time out with 502 (proxy exceeded retries), then:
   - Increase the KubeAI helm chart `proxy` or HTTP `requestTimeout` value (chart-level) if available, or
   - Use streaming mode in Open WebUI and instruct clients to support streaming, OR
   - Route the model to a faster worker (GPU or high-CPU node) with the appropriate resource profile.

