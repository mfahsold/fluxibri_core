---
title: "Multi-Node Quick Reference Card"
summary: Essential commands and configuration snippets for multi-node deployment (UPDATED with actual tokens)
updated: 2025-11-04
---

# Multi-Node Quick Reference Card

> **⚠️ DEVELOPMENT CREDENTIALS**: This guide contains actual K3s tokens and configuration.  
> **CRITICAL**: Rotate all credentials before production! See [docs/transfer.md](../../transfer.md).

## Network Topology (Current Setup - 2025-11-04)

```
Raspberry Pi 5 (192.168.1.12)          Worker Node (TBD)
┌─────────────────────────┐            ┌──────────────────────┐
│ Coordinator (raspiLlm8850) │         │ RPi5 #2 / Laptop     │
│ • Redis :6379          │◄───────────┤ • Worker Small :8082 │
│ • Orchestrator :9000   │            │ • Worker Big :8083   │
│ • API Server :8100     │            │ • CPU/GPU Accel      │
│ • Retriever :9001      │            │ • K3s Agent          │
│ • Embed Server :8125   │            └──────────────────────┘
│ • Worker Micro :8081   │
│ • K3s Server :6443     │
└─────────────────────────┘
```

**K3s Join Token** (for worker nodes):
```
K103907265a2a49343e08f40293e49cc59b051967530824c85e1fde397002100a4c::server:964424c81f0d81db2e33100f0c4d288c
```

---

## Quick Setup Commands

### On Raspberry Pi 5 (Coordinator - Already Configured!)

```bash
# 1. Clone repo
git clone https://github.com/mfahsold/fluxibri_core.git
cd fluxibri_core

# 2. Auto-generate config
./scripts/quick_multinode_setup.sh --role coordinator --ip 192.168.1.12

# 3. Edit HF_TOKEN
nano .env.local  # Add: HF_TOKEN=hf_xxxxxxxxxxxxx

# 4. Generate TLS certificates
./scripts/setup_tls.sh --hosts "orchestrator.local,192.168.1.12,<worker-ip>,retriever.local,worker.local"

# 5. Build and start
./scripts/quickstart.sh --force-build --prebuild-all
./fluxibri up --non-interactive
```

### On Worker Node (RPi5 #2, AMD Laptop, or any Linux machine)

```bash
```bash
# 1. Clone repo
git clone https://github.com/mfahsold/fluxibri_core.git
cd fluxibri_core

# 2. JOIN K3S CLUSTER FIRST
curl -sfL https://get.k3s.io | K3S_URL=https://192.168.1.12:6443 \
  K3S_TOKEN=K103907265a2a49343e08f40293e49cc59b051967530824c85e1fde397002100a4c::server:964424c81f0d81db2e33100f0c4d288c \
  sh -

# 3. Auto-generate Fluxibri worker config
./scripts/quick_multinode_setup.sh --role worker --ip <worker-ip> --coordinator-ip 192.168.1.12

# 4. Copy TLS certs from coordinator
scp -r codeai@192.168.1.12:~/fluxibri_core/certs ~/fluxibri_core/

# 5. Edit HF_TOKEN
nano .env.local  # Add: HF_TOKEN=hf_xxxxxxxxxxxxx

# 6. Build workers
./scripts/quickstart.sh --build-only

# 7. Start workers
docker compose -f deploy/compose/docker-compose.worker.yml up -d
```

---

## Validation Commands

### Test K3s Cluster
```bash
# From coordinator
kubectl get nodes -o wide
# Expected: 2+ nodes in Ready state

# Check worker node joined
kubectl get nodes | grep -v control-plane
```

### Test Redis Connectivity
```bash
# From worker
docker run --rm redis:7 redis-cli -h 192.168.1.12 -p 6379 -a fluxibri_multinode_2025 PING
# Expected: PONG
```

### List Registered Workers
```bash
# From coordinator (RPi5)
./fluxibri nodes list

# Expected output:
# NODE ID              SERVICE   TIER    ADDRESS               STATUS  LAST SEEN
# rpi5-micro-abc123    worker    micro   192.168.1.12:8081    active  2s ago
# worker-small-def456  worker    small   <worker-ip>:8082     active  1s ago
```
```

---

## Validation Commands

### Test Redis Connectivity
```bash
# From laptop
docker run --rm redis:7 redis-cli -h 192.168.2.50 -p 6379 -a fluxibri_multinode_2025 PING
# Expected: PONG
```

### List Registered Workers
```bash
# From RPi5
./fluxibri nodes list

# Expected output:
# NODE ID              SERVICE   TIER    ADDRESS               STATUS  LAST SEEN
# rpi5-micro-abc123    worker    micro   192.168.2.50:8081    active  2s ago
# laptop-small-def456  worker    small   192.168.2.109:8082   active  1s ago
# laptop-big-ghi789    worker    big     192.168.2.109:8083   active  3s ago
```

### Test Inference (from any machine)
```bash
# Micro tier (RPi5 CPU)
curl -X POST http://192.168.2.50:8100/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{"model":"llmd-micro","messages":[{"role":"user","content":"Hello"}]}'

# Small tier (Laptop GPU)
curl -X POST http://192.168.2.50:8100/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{"model":"llmd-small","messages":[{"role":"user","content":"Hello"}]}'
```

---

## Essential Configuration Snippets

### RPi5 .env.local (Minimal)
```bash
REDIS_URL=redis://:fluxibri_multinode_2025@192.168.2.50:6379/0
REDIS_PASSWORD=fluxibri_multinode_2025
ORCHESTRATOR_ADVERTISE_ADDR=192.168.2.50:9000
SERVICE_REGISTRY_ENABLED=1
WORKER_INSECURE=0
HF_TOKEN=hf_xxxxxxxxxxxxx
```

### Laptop .env.local (Minimal)
```bash
REDIS_URL=redis://:fluxibri_multinode_2025@192.168.2.50:6379/0
ORCHESTRATOR_ADDR=192.168.2.50:9000
SERVICE_REGISTRY_ENABLED=1
WORKER_SMALL_ADDR=192.168.2.109:8082
WORKER_BIG_ADDR=192.168.2.109:8083
GGML_USE_VULKAN=1
LLAMA_N_GPU_LAYERS=-1
ENABLE_ORCHESTRATOR=0
ENABLE_API_SERVER=0
ENABLE_REDIS=0
HF_TOKEN=hf_xxxxxxxxxxxxx
```

---

## Firewall Rules

### RPi5 (Coordinator)
```bash
# Allow worker connections
sudo ufw allow from 192.168.2.0/24 to any port 6379 proto tcp
sudo ufw allow from 192.168.2.0/24 to any port 9000 proto tcp
sudo ufw allow from 192.168.2.0/24 to any port 9001 proto tcp
sudo ufw allow from 192.168.2.0/24 to any port 8100 proto tcp
sudo ufw allow from 192.168.2.0/24 to any port 8125 proto tcp
sudo ufw reload
```

### Laptop (Worker)
```bash
# Allow orchestrator health checks
sudo ufw allow from 192.168.2.50 to any port 8082:8083 proto tcp
```

---

## Troubleshooting

### Workers Not Registering
```bash
# On laptop: Test Redis connectivity
docker run --rm redis:7 redis-cli -h 192.168.2.50 -p 6379 -a fluxibri_multinode_2025 PING

# Check worker logs
docker logs fluxibri-worker_small-1 | grep registry
```

### TLS Handshake Failures
```bash
# Check certificate SANs
openssl x509 -in certs/orchestrator.crt -noout -text | grep "IP:"
# Should include: IP:192.168.2.50, IP:192.168.2.109

# Regenerate if needed
./scripts/setup_tls.sh --hosts "orchestrator.local,192.168.2.50,192.168.2.109,retriever.local,worker.local"
```

### Slow GPU Inference
```bash
# On laptop: Verify GPU layers offloaded
docker logs fluxibri-worker_small-1 | grep n_gpu_layers
# Expected: n_gpu_layers = -1

# Check GPU available
vulkaninfo | grep deviceName
```

### Connection Refused
```bash
# Test gRPC connection
grpcurl -plaintext -d '{}' 192.168.2.109:8082 health.Health/Check

# Check worker container running
docker ps | grep worker
```

---

## Monitoring

### System Resources (RPi5)
```bash
vcgencmd measure_temp  # CPU temp
free -h               # RAM usage
df -h /               # Disk usage
```

### Active Connections
```bash
# On RPi5: Count laptop worker connections
docker exec fluxibri-redis-1 redis-cli -a fluxibri_multinode_2025 CLIENT LIST | grep 192.168.2.109
```

### Service Logs
```bash
# Orchestrator (RPi5)
docker logs -f fluxibri-orchestrator-1 | grep worker_selection

# Worker (Laptop)
docker logs -f fluxibri-worker_small-1
```

---

## Common Tasks

### Add New Model
```bash
# On RPi5
docker exec fluxibri-ollama-1 ollama pull qwen2.5:7b
docker restart fluxibri-ollama-1
```

### Restart Workers
```bash
# On laptop
docker compose -f deploy/compose/docker-compose.yml restart worker_small worker_big
```

### Update Fluxibri Code
```bash
# On both machines
git pull origin main
./scripts/quickstart.sh --force-build --prebuild-all
docker compose down && docker compose up -d
```

---

## Performance Targets

| Tier   | Node   | Device | Target Throughput |
| ------ | ------ | ------ | ----------------- |
| Micro  | RPi5   | CPU    | 1-3 tok/s         |
| Small  | Laptop | GPU    | 10-30 tok/s       |
| Big    | Laptop | GPU    | 5-15 tok/s        |
| Coding | Laptop | GPU    | 5-15 tok/s        |

---

## References

- **Full Guide**: `docs/2_how-to/deploy/Multinode_RPi5_Setup_Guide.md`
- **Architecture**: `docs/4_explanation/architecture/Multinode_Architecture.md`
- **RPi5 Setup**: `docs/2_how-to/deploy/Raspberry_Pi_5_Setup.md`
- **TLS Setup**: `scripts/ops/setup_tls.sh`
