# Hybrid Production + Experimental Deployment Plan

**Date:** 2025-11-10
**Objective:** Production KubeAI (default) + Experimental Petals (P2P distributed)

---

## Architecture

```
┌──────────────────────────────────────────────────────────────────┐
│                         USER LAYER                                │
│  OpenWebUI │ ComfyUI │ N8N                                       │
│     ▼           ▼        ▼                                        │
└────────────────┬─────────────────────────────────────────────────┘
                 │
                 ▼
┌──────────────────────────────────────────────────────────────────┐
│              PRODUCTION (Default - KubeAI/vLLM)                   │
│  • Qwen2.5-72B-Instruct (best open LLM)                          │
│  • DeepSeek-V3 (coding specialist)                               │
│  • Qwen2.5-7B-Instruct (fast, efficient)                         │
│  • FLUX.1-dev (best image generation)                            │
│  • SDXL-Lightning (fast image generation)                        │
└──────────────────────────────────────────────────────────────────┘
                 │
                 ▼
          RTX 4090 (FluxibriServer)
          Jetson Orin Nano (small models)

---

┌──────────────────────────────────────────────────────────────────┐
│            EXPERIMENTAL (Parallel - Petals P2P)                   │
│  • Llama-3.1-70B distributed across all nodes                    │
│  • Falcon-180B (when available)                                  │
│  • Research/testing only                                         │
└──────────────────────────────────────────────────────────────────┘
                 │
                 ▼
       ALL nodes (GPU + CPU + NPU)
       FluxibriServer + Jetson + Pi nodes
```

---

## Phase 1: Add Jetson to Cluster (NOW)

### Step 1.1: Join Jetson to K3s

**On Jetson (192.168.1.155):**
```bash
ssh codeaijetson@192.168.1.155
bash /tmp/join_k3s_cluster.sh
```

### Step 1.2: Label Jetson Node

**From control node:**
```bash
# Wait for node to appear
kubectl get nodes --watch

# Label for edge workloads
kubectl label node codeaijetson-desktop node.fluxibri.dev/type=edge
kubectl label node codeaijetson-desktop node.fluxibri.dev/gpu=tegra-orin
kubectl label node codeaijetson-desktop node.fluxibri.dev/ram=8gb
```

### Step 1.3: Verify Jetson Joined

```bash
kubectl get nodes -o wide
# Should show: codeaijetson-desktop   Ready    worker
```

---

## Phase 2: Deploy Best Current Models (Production)

### Research Results: Top Models January 2025

#### LLM Models (Text Generation)

**Tier 1 - Best Overall (70B+):**
1. **Qwen2.5-72B-Instruct** - Top on Chatbot Arena, beats DeepSeek-V3
2. **DeepSeek-V3** - Excellent for coding, recently overtaken by Qwen
3. **Llama-3.1-70B-Instruct** - Solid all-rounder, Meta's best

**Tier 2 - Balanced (7-14B):**
4. **Qwen2.5-14B-Instruct** - Best quality/size ratio
5. **Qwen2.5-7B-Instruct** - Already deployed, keep
6. **Gemma-2-9B-it** - Google's efficient model

**Tier 3 - Fast/Edge (1-3B):**
7. **Qwen2.5-3B-Instruct** - For Jetson Orin Nano
8. **Phi-3.5-mini-instruct** - Microsoft's 3.8B, good reasoning

#### Image Generation Models

**Tier 1 - Best Quality:**
1. **FLUX.1-dev** - Current leader, best text rendering, prompt adherence
2. **FLUX.1-schnell** - Fast version of FLUX

**Tier 2 - Speed Optimized:**
3. **SDXL-Lightning** - 2-step generation, 200ms latency
4. **SDXL-Turbo** - Real-time generation

**Tier 3 - Specialized:**
5. **RealVisXL-V5.0** - Photorealistic humans
6. **Animagine-XL-3.1** - Anime/manga style

### Step 2.1: Deploy LLM Models to KubeAI

```bash
kubectl apply -f - <<EOF
---
# =============================================================================
# Qwen2.5-72B-Instruct (Best overall LLM - Jan 2025)
# =============================================================================
apiVersion: kubeai.fluxibri.dev/v1alpha1
kind: Model
metadata:
  name: qwen2-5-72b-instruct
  namespace: kubeai-system
  labels:
    tier: xlarge
    model-family: qwen
    framework: vllm
spec:
  model:
    huggingface:
      repository: Qwen/Qwen2.5-72B-Instruct
      revision: main
  backend:
    type: vllm
    image: vllm/vllm-openai:latest
    args:
      - "--gpu-memory-utilization=0.90"
      - "--kv-cache-dtype=fp8"
      - "--enable-prefix-caching"
      - "--max-model-len=32768"
      - "--quantization=awq"  # 4-bit to fit in 24GB
      - "--tensor-parallel-size=1"
  resources:
    requests:
      nvidia.com/gpu: 1
      memory: 24Gi
    limits:
      nvidia.com/gpu: 1
      memory: 32Gi
  minReplicas: 0  # Scale to 0 when idle
  maxReplicas: 1
---
# =============================================================================
# Qwen2.5-14B-Instruct (Balanced quality/performance)
# =============================================================================
apiVersion: kubeai.fluxibri.dev/v1alpha1
kind: Model
metadata:
  name: qwen2-5-14b-instruct
  namespace: kubeai-system
  labels:
    tier: medium
    model-family: qwen
    framework: vllm
spec:
  model:
    huggingface:
      repository: Qwen/Qwen2.5-14B-Instruct
      revision: main
  backend:
    type: vllm
    args:
      - "--gpu-memory-utilization=0.85"
      - "--kv-cache-dtype=fp8"
      - "--enable-prefix-caching"
      - "--max-model-len=16384"
  resources:
    requests:
      nvidia.com/gpu: 1
      memory: 16Gi
    limits:
      nvidia.com/gpu: 1
      memory: 20Gi
  minReplicas: 0
  maxReplicas: 2
---
# =============================================================================
# Qwen2.5-3B-Instruct (Edge model for Jetson Orin Nano)
# =============================================================================
apiVersion: kubeai.fluxibri.dev/v1alpha1
kind: Model
metadata:
  name: qwen2-5-3b-instruct
  namespace: kubeai-system
  labels:
    tier: edge
    model-family: qwen
    framework: ollama  # Use Ollama for ARM devices
spec:
  model:
    ollama:
      name: qwen2.5:3b-instruct
  backend:
    type: ollama
    image: ollama/ollama:latest
  nodeSelector:
    node.fluxibri.dev/type: edge
  resources:
    requests:
      memory: 4Gi
    limits:
      memory: 6Gi
  minReplicas: 1  # Keep one always ready on Jetson
  maxReplicas: 1
---
# =============================================================================
# DeepSeek-V3 (Coding specialist)
# =============================================================================
apiVersion: kubeai.fluxibri.dev/v1alpha1
kind: Model
metadata:
  name: deepseek-v3
  namespace: kubeai-system
  labels:
    tier: xlarge
    use-case: coding
    framework: vllm
spec:
  model:
    huggingface:
      repository: deepseek-ai/DeepSeek-V3
      revision: main
  backend:
    type: vllm
    args:
      - "--gpu-memory-utilization=0.90"
      - "--kv-cache-dtype=fp8"
      - "--enable-prefix-caching"
      - "--max-model-len=16384"
      - "--quantization=awq"
  resources:
    requests:
      nvidia.com/gpu: 1
      memory: 24Gi
    limits:
      nvidia.com/gpu: 1
      memory: 32Gi
  minReplicas: 0
  maxReplicas: 1
EOF
```

### Step 2.2: Deploy Diffusion Models to ComfyUI

```bash
kubectl apply -f - <<EOF
---
# =============================================================================
# FLUX.1-dev (Best image generation model - Jan 2025)
# =============================================================================
apiVersion: v1
kind: ConfigMap
metadata:
  name: comfyui-models
  namespace: kubeai-system
data:
  flux1-dev.yaml: |
    checkpoints:
      - name: FLUX.1-dev
        url: https://huggingface.co/black-forest-labs/FLUX.1-dev/resolve/main/flux1-dev.safetensors
        path: /models/checkpoints/flux1-dev.safetensors

    loras:
      - name: FLUX.1-Realism-LoRA
        url: https://huggingface.co/XLabs-AI/flux-RealismLora/resolve/main/lora.safetensors
        path: /models/loras/flux-realism.safetensors

  sdxl-lightning.yaml: |
    checkpoints:
      - name: SDXL-Lightning-2step
        url: https://huggingface.co/ByteDance/SDXL-Lightning/resolve/main/sdxl_lightning_2step_unet.safetensors
        path: /models/checkpoints/sdxl-lightning-2step.safetensors

      - name: RealVisXL-V5
        url: https://civitai.com/api/download/models/789646
        path: /models/checkpoints/realvisxl-v5.safetensors
---
apiVersion: batch/v1
kind: Job
metadata:
  name: comfyui-download-models
  namespace: kubeai-system
spec:
  template:
    spec:
      initContainers:
      - name: download-flux
        image: curlimages/curl:latest
        command:
        - sh
        - -c
        - |
          mkdir -p /models/checkpoints /models/loras
          echo "Downloading FLUX.1-dev (12GB)..."
          curl -L "https://huggingface.co/black-forest-labs/FLUX.1-dev/resolve/main/flux1-dev.safetensors" \
            -o /models/checkpoints/flux1-dev.safetensors

          echo "Downloading SDXL-Lightning (7GB)..."
          curl -L "https://huggingface.co/ByteDance/SDXL-Lightning/resolve/main/sdxl_lightning_2step.safetensors" \
            -o /models/checkpoints/sdxl-lightning-2step.safetensors
        volumeMounts:
        - name: models
          mountPath: /models
      containers:
      - name: done
        image: busybox
        command: ['sh', '-c', 'echo "Models downloaded"']
      restartPolicy: OnFailure
      volumes:
      - name: models
        persistentVolumeClaim:
          claimName: comfyui-models
---
apiVersion: v1
kind: PersistentVolumeClaim
metadata:
  name: comfyui-models
  namespace: kubeai-system
spec:
  accessModes:
  - ReadWriteOnce
  storageClassName: local-path
  resources:
    requests:
      storage: 50Gi  # FLUX + SDXL + LoRAs
EOF
```

---

## Phase 3: Configure Client Applications

### Step 3.1: Configure OpenWebUI

```bash
# Get current OpenWebUI config
kubectl get statefulset open-webui -n kubeai-system -o yaml > /tmp/openwebui-backup.yaml

# Update OpenWebUI environment
kubectl set env statefulset/open-webui -n kubeai-system \
  OPENAI_API_BASE=http://kubeai.kubeai-system.svc.cluster.local/v1 \
  OPENAI_API_KEY=sk-dummy

# Add models to OpenWebUI
kubectl exec -n kubeai-system open-webui-0 -- sh -c '
cat > /app/backend/data/models.json <<EOF
{
  "models": [
    {
      "id": "qwen2-5-72b-instruct",
      "name": "Qwen 2.5 72B (Best Overall)",
      "endpoint": "http://kubeai.kubeai-system.svc.cluster.local/v1",
      "default": true
    },
    {
      "id": "qwen2-5-14b-instruct",
      "name": "Qwen 2.5 14B (Balanced)",
      "endpoint": "http://kubeai.kubeai-system.svc.cluster.local/v1"
    },
    {
      "id": "qwen2-5-7b-instruct",
      "name": "Qwen 2.5 7B (Fast)",
      "endpoint": "http://kubeai.kubeai-system.svc.cluster.local/v1"
    },
    {
      "id": "deepseek-v3",
      "name": "DeepSeek V3 (Coding)",
      "endpoint": "http://kubeai.kubeai-system.svc.cluster.local/v1"
    },
    {
      "id": "qwen2-5-3b-instruct",
      "name": "Qwen 2.5 3B (Edge/Jetson)",
      "endpoint": "http://kubeai.kubeai-system.svc.cluster.local/v1"
    }
  ]
}
EOF
'

# Restart OpenWebUI
kubectl rollout restart statefulset/open-webui -n kubeai-system
```

### Step 3.2: Configure N8N

```yaml
# Create N8N workflow template for KubeAI
kubectl apply -f - <<EOF
apiVersion: v1
kind: ConfigMap
metadata:
  name: n8n-kubeai-template
  namespace: kubeai-system
data:
  kubeai-chat.json: |
    {
      "name": "KubeAI Chat Template",
      "nodes": [
        {
          "parameters": {
            "model": "qwen2-5-72b-instruct",
            "options": {
              "baseURL": "http://kubeai.kubeai-system.svc.cluster.local/v1"
            }
          },
          "name": "OpenAI Chat Model",
          "type": "@langchain/openai.ChatOpenAI",
          "position": [250, 300]
        }
      ]
    }
EOF

# Import into N8N
kubectl exec -n kubeai-system deployment/n8n -- sh -c '
n8n import:workflow --input=/config/kubeai-chat.json
'
```

### Step 3.3: Configure ComfyUI

```bash
# ComfyUI will auto-detect models in /models directory
# Create default workflow with FLUX.1

kubectl exec -n kubeai-system deployment/comfyui -- sh -c '
cat > /root/ComfyUI/user/default/workflows/flux-default.json <<EOF
{
  "nodes": [
    {"type": "CheckpointLoaderSimple", "pos": [10, 10], "outputs": ["MODEL", "CLIP", "VAE"]},
    {"type": "CLIPTextEncode", "pos": [200, 50], "inputs": {"clip": 0}, "outputs": ["CONDITIONING"]},
    {"type": "KSampler", "pos": [400, 100], "inputs": {"model": 0, "positive": 1}, "outputs": ["LATENT"]},
    {"type": "VAEDecode", "pos": [600, 150], "inputs": {"samples": 0, "vae": 2}, "outputs": ["IMAGE"]},
    {"type": "SaveImage", "pos": [800, 200], "inputs": {"images": 0}}
  ],
  "config": {
    "checkpoint": "flux1-dev.safetensors",
    "steps": 20,
    "cfg": 7.0
  }
}
EOF
'
```

---

## Phase 4: Deploy Petals Experimental Environment

### Step 4.1: Deploy Petals Servers (Separate from Production)

**Philosophy:** Run Petals **outside K3s** to avoid interfering with production.

#### 4.1.1: FluxibriServer (GPU Node)

```bash
# SSH to FluxibriServer
ssh codeai@192.168.1.215

# Create Petals directory
mkdir -p ~/petals-experimental
cd ~/petals-experimental

# Install Petals
pip install petals

# Create systemd service
sudo tee /etc/systemd/system/petals-gpu.service > /dev/null <<EOF
[Unit]
Description=Petals P2P Inference Server (GPU)
After=network.target

[Service]
Type=simple
User=codeai
WorkingDirectory=/home/codeai/petals-experimental
Environment="CUDA_VISIBLE_DEVICES=0"
ExecStart=/usr/local/bin/python3 -m petals.cli.run_server \\
  --model meta-llama/Llama-3.1-70B-Instruct \\
  --device cuda \\
  --torch_dtype float16 \\
  --num_blocks 20 \\
  --host_maddrs /ip4/0.0.0.0/tcp/31337 \\
  --public_name FluxibriServer-GPU-Experimental \\
  --dht_prefix llama-70b-fluxibri-experimental \\
  --port 31337
Restart=on-failure
RestartSec=30

[Install]
WantedBy=multi-user.target
EOF

# Enable and start
sudo systemctl daemon-reload
sudo systemctl enable petals-gpu
sudo systemctl start petals-gpu

# Check status
sudo systemctl status petals-gpu
sudo journalctl -u petals-gpu -f
```

#### 4.1.2: Jetson Orin Nano (NPU/GPU Node)

```bash
ssh codeaijetson@192.168.1.155

# Install Petals (ARM optimized)
pip3 install petals

# Get initial peer from FluxibriServer logs
INITIAL_PEER=$(ssh codeai@192.168.1.215 "sudo journalctl -u petals-gpu | grep 'Initial peer' | tail -1")

# Create systemd service
sudo tee /etc/systemd/system/petals-jetson.service > /dev/null <<EOF
[Unit]
Description=Petals P2P Inference Server (Jetson Orin Nano)
After=network.target

[Service]
Type=simple
User=codeaijetson
WorkingDirectory=/home/codeaijetson/petals-experimental
ExecStart=/usr/bin/python3 -m petals.cli.run_server \\
  --model meta-llama/Llama-3.1-70B-Instruct \\
  --device cuda \\
  --torch_dtype float16 \\
  --num_blocks 25 \\
  --initial_peers /ip4/192.168.1.215/tcp/31337/p2p/PLACEHOLDER \\
  --public_name Jetson-Orin-Experimental \\
  --dht_prefix llama-70b-fluxibri-experimental
Restart=on-failure
RestartSec=30

[Install]
WantedBy=multi-user.target
EOF

# Enable and start
sudo systemctl daemon-reload
sudo systemctl enable petals-jetson
sudo systemctl start petals-jetson
```

#### 4.1.3: Pi Workers (CPU Nodes)

```bash
# On each Pi node (192.168.1.13, 192.168.1.220)
for NODE in codeai@192.168.1.13 codeai@192.168.1.220; do
  ssh $NODE "
    pip install petals

    sudo tee /etc/systemd/system/petals-cpu.service > /dev/null <<'EOF'
[Unit]
Description=Petals P2P Inference Server (CPU)
After=network.target

[Service]
Type=simple
User=codeai
WorkingDirectory=/home/codeai/petals-experimental
ExecStart=/usr/local/bin/python3 -m petals.cli.run_server \\
  --model meta-llama/Llama-3.1-70B-Instruct \\
  --device cpu \\
  --torch_dtype float32 \\
  --num_blocks 15 \\
  --initial_peers /ip4/192.168.1.215/tcp/31337/p2p/PLACEHOLDER \\
  --public_name \$(hostname)-CPU-Experimental \\
  --dht_prefix llama-70b-fluxibri-experimental
Restart=on-failure
RestartSec=30

[Install]
WantedBy=multi-user.target
EOF

    sudo systemctl daemon-reload
    sudo systemctl enable petals-cpu
    sudo systemctl start petals-cpu
  "
done
```

### Step 4.2: Create Petals Test Client

```bash
cat > /home/codeai/fluxibri_core/test_petals_swarm.py <<'EOF'
#!/usr/bin/env python3
"""
Test Petals P2P distributed inference swarm
"""
import torch
from transformers import AutoTokenizer
from petals import AutoDistributedModelForCausalLM
import time

MODEL_NAME = "meta-llama/Llama-3.1-70B-Instruct"
DHT_PREFIX = "llama-70b-fluxibri-experimental"
INITIAL_PEERS = ["/ip4/192.168.1.215/tcp/31337/p2p/PLACEHOLDER"]

print(f"🐝 Connecting to Petals swarm: {MODEL_NAME}")
print(f"DHT Prefix: {DHT_PREFIX}")
print(f"Initial Peers: {INITIAL_PEERS}")

# Load tokenizer
tokenizer = AutoTokenizer.from_pretrained(MODEL_NAME)

# Connect to distributed model
print("\n📡 Connecting to swarm...")
model = AutoDistributedModelForCausalLM.from_pretrained(
    MODEL_NAME,
    dht_prefix=DHT_PREFIX,
    initial_peers=INITIAL_PEERS,
    torch_dtype=torch.float16,
)

print("✅ Connected to swarm!")
print(f"Active peers: {len(model.dht.get_visible_maddrs())}")

# Test inference
prompt = "Explain how distributed P2P inference works in simple terms:"
print(f"\n🚀 Running inference...")
print(f"Prompt: {prompt}")

start = time.time()
inputs = tokenizer(prompt, return_tensors="pt")
outputs = model.generate(**inputs, max_new_tokens=256, temperature=0.7)
latency = time.time() - start

response = tokenizer.decode(outputs[0], skip_special_tokens=True)
print(f"\n📝 Response:\n{response}")
print(f"\n⏱️ Latency: {latency:.2f}s")
print(f"✅ Tokens/sec: {256 / latency:.2f}")
EOF

chmod +x /home/codeai/fluxibri_core/test_petals_swarm.py
```

---

## Phase 5: Verification & Testing

### Step 5.1: Verify All Nodes in K3s

```bash
kubectl get nodes -o wide
# Should show: raspillm8850, codeai-fluxibriserver, pi-worker-1, codeaijetson-desktop
```

### Step 5.2: Verify KubeAI Models Deployed

```bash
kubectl get models -n kubeai-system
# Should show: qwen2-5-72b-instruct, qwen2-5-14b-instruct, qwen2-5-7b-instruct, deepseek-v3, qwen2-5-3b-instruct
```

### Step 5.3: Test OpenWebUI Access

```bash
# Open in browser
echo "OpenWebUI: http://openwebui.fluxibri.lan"
echo "Or: http://192.168.1.13 (via Traefik)"

# Test chat with Qwen2.5-72B
curl -X POST http://kubeai.kubeai-system.svc.cluster.local/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{
    "model": "qwen2-5-72b-instruct",
    "messages": [{"role": "user", "content": "Hello, test message"}],
    "max_tokens": 50
  }'
```

### Step 5.4: Test ComfyUI with FLUX

```bash
echo "ComfyUI: http://comfyui.fluxibri.lan"
# Generate test image with FLUX.1-dev
```

### Step 5.5: Test Petals Swarm

```bash
python3 /home/codeai/fluxibri_core/test_petals_swarm.py
# Should connect to all Petals nodes and run 70B inference
```

---

## Summary

**Production (Default):**
- ✅ KubeAI + vLLM with best 2025 models (Qwen2.5-72B, DeepSeek-V3, FLUX.1)
- ✅ OpenWebUI, N8N, ComfyUI configured with KubeAI endpoints
- ✅ Jetson Orin Nano added to K3s for edge inference

**Experimental (Parallel):**
- ✅ Petals P2P swarm for 70B distributed inference
- ✅ All nodes participating (GPU + NPU + CPU)
- ✅ Separate from production (no interference)

---

## Next Steps

Ready to execute? I'll:
1. Help you run the Jetson join script
2. Deploy the production models
3. Configure the client apps
4. Set up Petals experimental environment

Let me know when you're ready!
