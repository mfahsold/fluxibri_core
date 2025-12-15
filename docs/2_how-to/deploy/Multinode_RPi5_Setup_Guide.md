---
title: "Multi-Node Setup: Raspberry Pi 5 + Workers"
summary: Step-by-step guide for deploying Fluxibri with RPi5 as coordinator and worker nodes (RPi5 #2, AMD Laptop, or other hardware)
updated: 2025-11-04
---

# Multi-Node Deployment: Raspberry Pi 5 + Workers

> **⚠️ SECURITY NOTE**: This guide contains **actual K3s join tokens and configuration** for development/testing.  
> **CRITICAL**: Rotate all tokens, passwords, and keys before production deployment!  
> See `docs/transfer.md` for current credentials (gitignored, not committed to public repos).

## 📚 Related Guides

**Core Deployment**:
- [KubeAI + Open WebUI Configuration](./Open_WebUI_KubeAI_Configuration_Guide.md) - Complete setup for Open WebUI with KubeAI
- [Open WebUI UX Optimization](./Open_WebUI_UX_Optimization_Settings.md) - Performance tuning and best practices
- [KubeAI Quick Reference](./KubeAI_Quick_Reference.md) - Common commands and troubleshooting

**Deployment Patterns**:
- [Docker Compose Multi-Node](./Multinode_RPi5_Setup_Guide.md) - This guide (legacy pattern)
- [K3s + KubeAI Setup](./Add_Second_Pi5_to_KubeAI_Cluster.md) - Kubernetes-native deployment (recommended)
- [CPU Worker Setup](./KubeAI_CPU_Worker_Setup.md) - Add x86_64 CPU workers to KubeAI cluster

## 🎯 What You'll Build

**Multiple machines working together as one AI inference system**:

| Machine                        | Role                | Services                                    | Performance                   |
| ------------------------------ | ------------------- | ------------------------------------------- | ----------------------------- |
| **Raspberry Pi 5**             | Brain (Coordinator) | Orchestrator, Redis, API Server, K3s Server | Lightweight tasks (1-3 tok/s) |
| **RPi5 #2 / Laptop / Desktop** | Muscle (Worker)     | CPU/GPU-accelerated workers, K3s Agent      | Heavy tasks (10-30 tok/s)     |

**Benefits**:
- ✅ **Energy Efficient**: RPi5 coordinator handles small tasks 24/7 (~5W), workers only for heavy work
- ✅ **Fault Tolerant**: If workers sleep, RPi5 keeps serving light requests
- ✅ **Scalable**: Add more workers easily (RPi5, laptop, desktop, any K3s-compatible hardware)
- ✅ **Fast**: Automatic routing to fastest available worker

**Total Setup Time**: ~2-3 hours (includes RPi5 preparation + build time)

**📚 Quick Reference**: For tokens/keys/configuration, see [`docs/transfer.md`](../../transfer.md)

---

## 📋 Before You Start (Checklist)

### What You Need

**Hardware**:
- ✅ Raspberry Pi 5 (4GB+ RAM, 8GB recommended)
- ✅ Laptop with GPU (Intel/AMD/NVIDIA with Vulkan or OpenCL)
- ✅ Both connected to same WiFi/Ethernet network
- ✅ Reliable power for RPi5 (27W USB-C PD adapter)

**Software** (on both machines):
- ✅ Docker 20.10+ (`docker --version`)
- ✅ Git (`git --version`)
- ✅ Go 1.23+ (`go version`) - only if building from source
- ✅ Hugging Face account with read token ([create here](https://huggingface.co/settings/tokens))

**Network**:
- ✅ Both machines on `192.168.2.0/24` network (or adjust IPs in guide)
- ✅ Ability to set static IPs (via router DHCP reservation or device settings)

### Time Budget

| Phase                   | Duration | Can Skip?               |
| ----------------------- | -------- | ----------------------- |
| 1. Network Setup        | 15 min   | ❌ Required              |
| 2. RPi5 System Prep     | 30 min   | ✅ If already configured |
| 3. RPi5 Build & Deploy  | 60 min   | ❌ Required (one-time)   |
| 4. Laptop Worker Setup  | 20 min   | ❌ Required              |
| 5. Testing & Validation | 10 min   | ❌ Required              |

**Total**: ~2h 15min (or ~1h if RPi5 already configured)

---

## 🏗️ Architecture Overview

## 🏗️ Architecture Overview

**Simple Mental Model**: RPi5 is the "boss" that assigns work, Laptop is the "worker" that does heavy lifting.

```
┌──────────────────────────────────────────────────────────────────────┐
│                Local Network (192.168.1.0/24)                        │
│                                                                       │
│  ┌─────────────────────────────────────────────────────────────┐    │
│  │  🧠 Raspberry Pi 5 (192.168.1.12) - COORDINATOR             │    │
│  │  Hostname: raspiLlm8850                                      │    │
│  ├──────────────────────────────────────────────────────────────┤   │
│  │  Services Running:                                           │    │
│  │  📊 Redis (port 6379)        → Worker registry/job queue    │    │
│  │  🎯 Orchestrator (port 9000) → Routes jobs to workers       │    │
│  │  🌐 API Server (port 8100)   → OpenAI-compatible endpoint   │    │
│  │  🔍 Retriever (port 9001)    → RAG/search engine            │    │
│  │  🧮 Embed Server (port 8125) → Text embeddings              │    │
│  │  ⚡ Worker Micro (CPU-only)  → Handles light tasks          │    │
│  │  ☸️  K3s Server (port 6443)  → Kubernetes control-plane     │    │
│  └──────────────────────────────────────────────────────────────┘    │
│                           ▲                                           │
│                           │ gRPC + Redis Registry + K3s              │
│                           │ (Workers phone home to register)          │
│                           │                                           │
│  ┌─────────────────────────▼──────────────────────────────────┐      │
│  │  💪 RPi5 #2 / AMD Laptop - WORKER                          │      │
│  │  IP: TBD (assign during setup)                              │    │
│  ├──────────────────────────────────────────────────────────────┤    │
│  │  Services Running:                                           │    │
│  │  🚀 Worker Small (CPU/GPU) → Medium models (7B params)      │    │
│  │  🦾 Worker Big (CPU/GPU)   → Large models (14B+ params)     │    │
│  │  📡 Connects to Redis:  redis://192.168.1.12:6379           │    │
│  │  📡 Registers with:     orchestrator://192.168.1.12:9000    │    │
│  │  ☸️  K3s Agent         → Joins cluster at 192.168.1.12:6443 │    │
│  └──────────────────────────────────────────────────────────────┘    │
└──────────────────────────────────────────────────────────────────────┘
```

**How It Works**:

1. **User sends request** → `http://192.168.1.12:8100/v1/chat/completions`
2. **API Server forwards** → Orchestrator (port 9000)
3. **Orchestrator checks Redis** → "Which workers are alive and capable?"
4. **Orchestrator routes job**:
   - Small query (tier: micro) → RPi5 CPU worker
   - Medium query (tier: small) → Worker node (small)
   - Large query (tier: big) → Worker node (big)
5. **Worker generates tokens** → Streams back to Orchestrator → Client

**📋 Current Configuration** (as of 2025-11-04):
- **Coordinator IP**: `192.168.1.12` (raspiLlm8850)
- **K3s Join Token**: See `docs/transfer.md` (rotate before production!)
- **SSH**: ✅ Enabled on coordinator
- **GitHub PAT**: See `docs/transfer.md` (rotate before production!)

---

## 🚦 Setup Workflow (Visual Roadmap)

```
START
  │
  ├─► Phase 1: Network Setup (15 min)
  │    ├─ Verify coordinator IP: 192.168.1.12 (already configured!)
  │    ├─ Assign static IP to worker node (recommended)
  │    ├─ Open firewall ports (6379, 9000, 9001, 8100, 6443)
  │    └─ Test connectivity (ping 192.168.1.12)
  │
  ├─► Phase 2: RPi5 Preparation (30 min, skip if already done)
  │    ├─ Update system packages
  │    ├─ Configure 4GB swap
  │    ├─ Tune filesystem & kernel
  │    └─ Install Docker + Go
  │
  ├─► Phase 3: RPi5 Deployment (60 min)
  │    ├─ Clone repo
  │    ├─ Generate config (.env.local)
  │    ├─ Generate TLS certificates
  │    ├─ Build Fluxibri (slow step: llama.cpp compilation)
  │    └─ Start coordinator services
  │
  ├─► Phase 4: Laptop Worker Setup (20 min)
  │    ├─ Clone repo (or use existing)
  │    ├─ Generate worker config (.env.local)
  │    ├─ Copy TLS certs from RPi5
  │    ├─ Build GPU workers
  │    └─ Start workers
  │
  └─► Phase 5: Validation (10 min)
       ├─ Test Redis connectivity
       ├─ Verify worker registration
       ├─ Test end-to-end inference
       └─ Monitor logs
         │
         └─► SUCCESS! 🎉
```

---

### Network Requirements
- Both machines on same LAN (`192.168.2.0/24`)
- Static IP addresses (or DHCP reservations):
  - **Raspberry Pi 5**: `192.168.2.50` (recommended)
  - **Laptop**: `192.168.2.109` (current)
- Firewall rules allow:
  - TCP 6379 (Redis)
  - TCP 9000 (Orchestrator gRPC)
  - TCP 9001 (Retriever gRPC)
  - TCP 8100 (API Server HTTP)
  - TCP 8125 (Embed Server gRPC)

### Raspberry Pi 5 Preparation
See: `docs/2_how-to/deploy/Raspberry_Pi_5_Setup.md`

**Critical Steps**:
1. ✅ 4GB zram swap (for llama.cpp compilation)
2. ✅ ext4 filesystem tuning (noatime, commit=60)
3. ✅ Kernel buffer tuning (vm.dirty_ratio, vm.swappiness)
4. ✅ Docker installed (latest stable)
5. ✅ Git, build-essential, Go 1.23+
6. ✅ SD card TRIM enabled (weekly cron)

**Recommended Hardware**:
- Raspberry Pi 5 8GB RAM (minimum 4GB)
- Active cooling (ICE Tower cooler or official case fan)
- Fast SD card (UHS-I U3, A2 rating) or NVMe SSD via PCIe
- Reliable power supply (27W USB-C PD)

### Laptop Preparation
- ✅ GPU drivers installed (Vulkan/OpenCL)
- ✅ Docker installed
- ✅ Git, build tools
- ✅ Sufficient disk space (10GB+ for models)

---

## 📍 Phase 1: Network Configuration (15 minutes)

**Goal**: Get both machines talking to each other with fixed IP addresses.

### Step 1.1: Set Static IP for Raspberry Pi 5

**Why**: RPi5 needs a predictable address so laptop workers know where to connect.

**Recommended IP**: `192.168.2.50` (adjust if your router uses a different subnet)

<details>
<summary><b>Option A: Using NetworkManager</b> (Raspberry Pi OS Desktop)</summary>

```bash
# On Raspberry Pi 5
nmcli con mod "$(nmcli -t -f NAME con show --active | head -1)" \
  ipv4.addresses 192.168.2.50/24 \
  ipv4.gateway 192.168.2.1 \
  ipv4.dns "192.168.2.1" \
  ipv4.method manual

nmcli con down "$(nmcli -t -f NAME con show --active | head -1)"
nmcli con up "$(nmcli -t -f NAME con show --active | head -1)"
```

**Success Check**:
```bash
ip addr show eth0 | grep "inet "
# Expected: inet 192.168.2.50/24
```
</details>

<details>
<summary><b>Option B: Using dhcpcd</b> (Raspberry Pi OS Lite)</summary>

```bash
# On Raspberry Pi 5
sudo tee -a /etc/dhcpcd.conf <<'EOF'
interface eth0
static ip_address=192.168.2.50/24
static routers=192.168.2.1
static domain_name_servers=192.168.2.1 8.8.8.8
EOF

sudo systemctl restart dhcpcd
```

**Success Check**:
```bash
ip addr show eth0 | grep "inet "
# Expected: inet 192.168.2.50/24
```
</details>

### Step 1.2: Verify Laptop Network

**Your laptop is already on**: `192.168.2.109` ✅

```bash
# Verify laptop can reach future RPi5 IP
ping -c 3 192.168.2.50
# If RPi5 not set up yet, this will fail - that's OK for now
```

### Step 1.3: Open Firewall Ports

**Why**: RPi5 needs to accept connections from laptop workers.

**On Raspberry Pi 5**:

<details>
<summary><b>Using ufw</b> (Ubuntu/Debian default)</summary>

```bash
sudo ufw allow from 192.168.2.0/24 to any port 6379 proto tcp comment "Redis"
sudo ufw allow from 192.168.2.0/24 to any port 9000 proto tcp comment "Orchestrator"
sudo ufw allow from 192.168.2.0/24 to any port 9001 proto tcp comment "Retriever"
sudo ufw allow from 192.168.2.0/24 to any port 8100 proto tcp comment "API Server"
sudo ufw allow from 192.168.2.0/24 to any port 8125 proto tcp comment "Embed Server"
sudo ufw reload
```

**Success Check**:
```bash
sudo ufw status | grep 6379
# Expected: 6379/tcp ALLOW 192.168.2.0/24
```
</details>

<details>
<summary><b>Using iptables</b> (manual firewall)</summary>

```bash
sudo iptables -A INPUT -s 192.168.2.0/24 -p tcp --dport 6379 -j ACCEPT
sudo iptables -A INPUT -s 192.168.2.0/24 -p tcp --dport 9000 -j ACCEPT
sudo iptables -A INPUT -s 192.168.2.0/24 -p tcp --dport 9001 -j ACCEPT
sudo iptables -A INPUT -s 192.168.2.0/24 -p tcp --dport 8100 -j ACCEPT
sudo iptables -A INPUT -s 192.168.2.0/24 -p tcp --dport 8125 -j ACCEPT
sudo netfilter-persistent save
```
</details>

**On Laptop** (allow orchestrator health checks):

```bash
# Fedora/RHEL with firewalld
sudo firewall-cmd --permanent --add-rich-rule='rule family="ipv4" source address="192.168.2.50" port port="8082-8083" protocol="tcp" accept'
sudo firewall-cmd --reload

# Ubuntu/Debian with ufw
sudo ufw allow from 192.168.2.50 to any port 8082:8083 proto tcp comment "Worker Health"
```

**✅ Phase 1 Complete** when:
- [ ] RPi5 has static IP `192.168.2.50`
- [ ] Laptop can ping `192.168.2.50` (after RPi5 is on network)
- [ ] Firewall ports open on both machines

---

## 🛠️ Phase 2: Raspberry Pi 5 System Preparation (30 minutes)

**Goal**: Optimize RPi5 for llama.cpp compilation and 24/7 operation.

**Can Skip If**: You already followed `docs/2_how-to/deploy/Raspberry_Pi_5_Setup.md`

### Critical Steps (Required)

#### 2.1: Increase Swap to 4GB

**Why**: llama.cpp build needs >3GB RAM, RPi5 has 4-8GB. Swap prevents OOM kills.

```bash
# On Raspberry Pi 5
sudo dphys-swapfile swapoff
sudo sed -i 's/^CONF_SWAPSIZE=.*/CONF_SWAPSIZE=4096/' /etc/dphys-swapfile
sudo dphys-swapfile setup
sudo dphys-swapfile swapon

# Verify
free -h | grep Swap
# Expected: Swap: 4.0Gi
```

#### 2.2: Install Docker

```bash
# On Raspberry Pi 5
curl -fsSL https://get.docker.com | sh
sudo usermod -aG docker $USER
newgrp docker  # or logout/login

# Verify
docker --version
# Expected: Docker version 24.0.0+
```

#### 2.3: Install Build Tools

```bash
# On Raspberry Pi 5
sudo apt update
sudo apt install -y git build-essential cmake golang-1.21

# Verify Go
go version
# Expected: go version go1.21+ linux/arm64
```

### Optional Optimizations (Recommended)

<details>
<summary><b>Filesystem Tuning</b> (reduces SD card wear)</summary>

```bash
# Add noatime to fstab
sudo sed -i 's/defaults/defaults,noatime,commit=60/' /etc/fstab
sudo mount -o remount /

# Enable weekly TRIM
sudo systemctl enable fstrim.timer
```
</details>

<details>
<summary><b>Kernel Buffer Tuning</b> (improves I/O performance)</summary>

```bash
sudo tee -a /etc/sysctl.conf <<'EOF'
vm.dirty_ratio = 10
vm.dirty_background_ratio = 5
vm.swappiness = 10
EOF

sudo sysctl -p
```
</details>

**✅ Phase 2 Complete** when:
- [ ] Swap is 4GB (`free -h` shows Swap: 4.0Gi)
- [ ] Docker installed and working (`docker ps` runs without sudo)
- [ ] Go 1.21+ installed (`go version` shows 1.21+)

---

### Step 2.1: Clone Repository

```bash
# On Raspberry Pi 5
cd ~
git clone https://github.com/mfahsold/fluxibri_core.git
cd fluxibri_core
```

### Step 2.2: Create `.env.local` (Main Node Config)

```bash
# On Raspberry Pi 5
cat > .env.local <<'EOF'
# =============================================================================
# Raspberry Pi 5 - Main Node Configuration
# =============================================================================
# Role: Orchestrator + Redis + API Server + Retriever + Embed Server + Worker Micro
# IP: 192.168.2.50
# Network: 192.168.2.0/24 LAN
# =============================================================================

# Docker Registry (local)
REGISTRY=localhost:5000
TAG=latest

# Redis Configuration (EXPOSED TO NETWORK)
REDIS_HOST=0.0.0.0                                    # Bind all interfaces
REDIS_PORT=6379
REDIS_URL=redis://:fluxibri_multinode_2025@192.168.2.50:6379/0  # Advertise public IP
REDIS_PASSWORD=fluxibri_multinode_2025                # CHANGE THIS!

# Orchestrator Configuration (EXPOSED TO NETWORK)
ORCHESTRATOR_HOST=0.0.0.0                             # Bind all interfaces
ORCHESTRATOR_GRPC_PORT=9000
ORCHESTRATOR_ADVERTISE_ADDR=192.168.2.50:9000         # Public gRPC address

# API Server Configuration (EXPOSED TO NETWORK)
API_SERVER_HOST=0.0.0.0                               # Bind all interfaces
API_SERVER_PORT=8100

# Retriever Configuration (EXPOSED TO NETWORK)
RETRIEVER_HOST=0.0.0.0
RETRIEVER_GRPC_PORT=9001
RETRIEVER_ADVERTISE_ADDR=192.168.2.50:9001

# Embed Server Configuration (EXPOSED TO NETWORK)
EMBED_GRPC_ADDR=192.168.2.50:8125
EMBED_GRPC_PORT=8125
EMBED_HOST=0.0.0.0

# Service Registry (ENABLED for multi-node)
SERVICE_REGISTRY_ENABLED=1
SERVICE_REGISTRY_TTL_SEC=30
SERVICE_REGISTRY_HEARTBEAT_INTERVAL_SEC=10
NODE_REGISTRY_BACKEND=redis

# TLS Configuration (will be generated in Phase 3)
WORKER_INSECURE=0                                     # Enable TLS
GRPC_INSECURE=0
RETRIEVER_INSECURE=0
EMBED_INSECURE=0
GRPC_CERT_FILE=/home/pi/fluxibri_core/certs/orchestrator.crt
GRPC_KEY_FILE=/home/pi/fluxibri_core/certs/orchestrator.key
GRPC_CA_FILE=/home/pi/fluxibri_core/certs/ca.crt
TLS_CERT=/home/pi/fluxibri_core/certs/orchestrator.crt
TLS_KEY=/home/pi/fluxibri_core/certs/orchestrator.key
RETRIEVER_TLS_CERT=/home/pi/fluxibri_core/certs/retriever.crt
RETRIEVER_TLS_KEY=/home/pi/fluxibri_core/certs/retriever.key
EMBED_TLS_CERT=/home/pi/fluxibri_core/certs/worker.crt
EMBED_TLS_KEY=/home/pi/fluxibri_core/certs/worker.key

# Local Worker Configuration (RPi5 runs micro tier CPU-only)
WORKER_MICRO_ENABLED=1
WORKER_MICRO_HEALTH_PORT=8081
WORKER_MICRO_ADDR=192.168.2.50:8081

# Hardware Settings (Raspberry Pi 5 ARM64)
LLAMA_N_GPU_LAYERS=0                                  # CPU-only (no GPU on RPi5)
MAKE_JOBS=4                                           # 4 cores
CMAKE_BUILD_PARALLEL_LEVEL=4
LLAMA_ARM_BASELINE=armv8.2-a+fp16                     # Optimize for Cortex-A76

# Model Paths
MODEL_CACHE=/home/pi/fluxibri-models
MICRO_MODEL_PATH=${MODEL_CACHE}/tinyllama-1.1b-chat-v1.0.Q4_K_M.gguf

# Ollama Backend (running on RPi5 for micro tier)
OLLAMA_HOST=http://192.168.2.50:11434
LLMD_MICRO_MODEL=qwen2.5:0.5b                         # Lightweight for RPi5
OLLAMA_CODING_MODEL=qwen2.5-coder:7b-instruct         # Will delegate to laptop worker

# Hugging Face Token (for model downloads)
HF_TOKEN=your_hf_token_here
HUGGINGFACE_TOKEN=${HF_TOKEN}
EOF
```

**CRITICAL**: Change `REDIS_PASSWORD` and `HF_TOKEN`!

### Step 2.3: Generate TLS Certificates

```bash
# On Raspberry Pi 5
cd ~/fluxibri_core

# Generate certificates with SANs for both RPi5 and laptop IPs
./scripts/setup_tls.sh --hosts "orchestrator.local,192.168.2.50,192.168.2.109,retriever.local,worker.local"

# Verify certificates generated
ls -la certs/
# Expected: ca.crt, ca.key, orchestrator.crt, orchestrator.key, retriever.crt, retriever.key, worker.crt, worker.key
```

### Step 2.4: Build and Deploy Stack

```bash
# On Raspberry Pi 5
cd ~/fluxibri_core

# Build everything (takes ~30-60 min on RPi5 due to llama.cpp compilation)
./scripts/quickstart.sh --force-build --prebuild-all

# Start stack
./fluxibri up --non-interactive
```

**Expected Services** (on RPi5):
- ✅ Redis (port 6379)
- ✅ Orchestrator (port 9000)
- ✅ API Server (port 8100)
- ✅ Retriever (port 9001)
- ✅ Embed Server (port 8125)
- ✅ Ollama (port 11434)
- ✅ Worker Micro (health port 8081)

---

## Phase 3: Laptop Configuration

### Step 3.1: Clone Repository

```bash
# On Laptop
cd ~
git clone https://github.com/mfahsold/fluxibri_core.git
cd fluxibri_core
```

### Step 3.2: Copy TLS Certificates from RPi5

```bash
# On Laptop
scp -r pi@192.168.2.50:~/fluxibri_core/certs ~/fluxibri_core/

# Verify certificates copied
ls -la ~/fluxibri_core/certs/
# Expected: ca.crt, worker.crt, worker.key
```

### Step 3.3: Create `.env.local` (Worker Node Config)

```bash
# On Laptop
cat > .env.local <<'EOF'
# =============================================================================
# Laptop - Hardware Worker Configuration
# =============================================================================
# Role: GPU Worker (Small + Big Tiers)
# IP: 192.168.2.109
# Connects to: Orchestrator (192.168.2.50:9000), Redis (192.168.2.50:6379)
# =============================================================================

# Docker Registry (local)
REGISTRY=localhost:5000
TAG=latest

# Redis Connection (CONNECT TO REMOTE RPi5)
REDIS_URL=redis://:fluxibri_multinode_2025@192.168.2.50:6379/0
REDIS_PASSWORD=fluxibri_multinode_2025                # Same as RPi5!

# Orchestrator Connection (CONNECT TO REMOTE RPi5)
ORCHESTRATOR_ADDR=192.168.2.50:9000
ORCHESTRATOR_ADVERTISE_ADDR=192.168.2.50:9000

# Retriever Connection (CONNECT TO REMOTE RPi5)
RETRIEVER_ADDR=192.168.2.50:9001

# Embed Server Connection (CONNECT TO REMOTE RPi5)
EMBED_GRPC_ADDR=192.168.2.50:8125

# Service Registry (ENABLED)
SERVICE_REGISTRY_ENABLED=1
SERVICE_REGISTRY_TTL_SEC=30
SERVICE_REGISTRY_HEARTBEAT_INTERVAL_SEC=10
NODE_REGISTRY_BACKEND=redis

# TLS Configuration (using certificates from RPi5)
WORKER_INSECURE=0                                     # Enable TLS
GRPC_INSECURE=0
RETRIEVER_INSECURE=0
EMBED_INSECURE=0
GRPC_CERT_FILE=/home/codeai/fluxibri_core/certs/worker.crt
GRPC_KEY_FILE=/home/codeai/fluxibri_core/certs/worker.key
GRPC_CA_FILE=/home/codeai/fluxibri_core/certs/ca.crt
TLS_CERT=/home/codeai/fluxibri_core/certs/worker.crt
TLS_KEY=/home/codeai/fluxibri_core/certs/worker.key

# Worker Configuration (GPU-accelerated)
WORKER_SMALL_ENABLED=1
WORKER_BIG_ENABLED=1
WORKER_SMALL_HEALTH_PORT=8082
WORKER_BIG_HEALTH_PORT=8083
WORKER_SMALL_ADDR=192.168.2.109:8082                  # Advertise laptop IP
WORKER_BIG_ADDR=192.168.2.109:8083

# Hardware Settings (Laptop GPU)
# Detect GPU and enable acceleration
GGML_USE_VULKAN=1                                     # For Intel/AMD/NVIDIA Vulkan
# GGML_USE_OPENCL=1                                   # Alternative for AMD
LLAMA_N_GPU_LAYERS=-1                                 # Offload all layers to GPU
MAKE_JOBS=8                                           # Adjust for laptop CPU cores
CMAKE_BUILD_PARALLEL_LEVEL=8

# Model Paths (shared with RPi5 if using NFS, or local copies)
MODEL_CACHE=/home/codeai/fluxibri-models
SMALL_MODEL_PATH=${MODEL_CACHE}/phi-3.5-mini-instruct/Phi-3.5-mini-Instruct-Q4_K_M.gguf
BIG_MODEL_PATH=${MODEL_CACHE}/mistral-7b-instruct-v0.2/mistral-7b-instruct-v0.2.Q4_K_M.gguf

# Ollama Backend (connect to RPi5 Ollama OR run local)
OLLAMA_HOST=http://192.168.2.50:11434                 # Use RPi5 Ollama
# OLLAMA_HOST=http://localhost:11434                  # Or run local Ollama

LLMD_SMALL_MODEL=qwen2.5:7b                           # GPU-accelerated tier
LLMD_BIG_MODEL=qwen2.5:14b                            # GPU-accelerated tier
OLLAMA_CODING_MODEL=command-r:35b-instruct            # Large model for laptop

# Hugging Face Token (for model downloads)
HF_TOKEN=your_hf_token_here
HUGGINGFACE_TOKEN=${HF_TOKEN}

# Disable services that run on RPi5 (coordinator only)
ENABLE_ORCHESTRATOR=0                                 # Don't run orchestrator on laptop
ENABLE_API_SERVER=0                                   # Don't run API server on laptop
ENABLE_RETRIEVER=0                                    # Don't run retriever on laptop
ENABLE_REDIS=0                                        # Don't run Redis on laptop
ENABLE_EMBED_SERVER=0                                 # Don't run embed server on laptop
EOF
```

**CRITICAL**: 
- Use **SAME** `REDIS_PASSWORD` as RPi5
- Update `HF_TOKEN` with your actual token
- Adjust paths to match your laptop home directory

### Step 3.4: Build Workers

```bash
# On Laptop
cd ~/fluxibri_core

# Build workers only (no need for full stack)
./scripts/quickstart.sh --build-only

# Or build specific workers
docker buildx bake -f deploy/config/docker-bake.hcl worker_small worker_big --push
```

### Step 3.5: Start Workers

```bash
# On Laptop
cd ~/fluxibri_core

# Option A: Use docker compose (workers only)
docker compose -f deploy/compose/docker-compose.yml up -d worker_small worker_big

# Option B: Run workers directly
./worker_small --tier=small --addr=192.168.2.109:8082 &
./worker_big --tier=big --addr=192.168.2.109:8083 &
```

---

## Phase 4: Validation

### Step 4.1: Verify Redis Connectivity

**From Laptop**:
```bash
# Test Redis connection from laptop
docker run --rm redis:7 redis-cli -h 192.168.2.50 -p 6379 -a fluxibri_multinode_2025 PING
# Expected: PONG
```

**From RPi5**:
```bash
# Check Redis is listening on all interfaces
docker exec fluxibri-redis-1 redis-cli -a fluxibri_multinode_2025 CONFIG GET bind
# Expected: bind 0.0.0.0

# Check connected clients
docker exec fluxibri-redis-1 redis-cli -a fluxibri_multinode_2025 CLIENT LIST
# Should show connections from 192.168.2.109 (laptop workers)
```

### Step 4.2: Verify Worker Registration

**On RPi5**:
```bash
# List registered workers
./fluxibri nodes list

# Expected output:
# NODE ID              SERVICE   TIER    ADDRESS               STATUS  LAST SEEN
# rpi5-micro-abc123    worker    micro   192.168.2.50:8081    active  2s ago
# laptop-small-def456  worker    small   192.168.2.109:8082   active  1s ago
# laptop-big-ghi789    worker    big     192.168.2.109:8083   active  3s ago
```

**Alternative: Query Redis directly**:
```bash
# On RPi5
docker exec fluxibri-redis-1 redis-cli -a fluxibri_multinode_2025 KEYS "fluxibri:registry:*"

# Get worker details
docker exec fluxibri-redis-1 redis-cli -a fluxibri_multinode_2025 HGETALL "fluxibri:registry:nodes:laptop-small-def456"
```

### Step 4.3: Test End-to-End Inference

**From RPi5** (using API):
```bash
# Test micro tier (should use RPi5 worker)
curl -X POST http://192.168.2.50:8100/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{
    "model": "llmd-micro",
    "messages": [{"role": "user", "content": "Hello from micro tier"}]
  }'

# Test small tier (should use laptop GPU worker)
curl -X POST http://192.168.2.50:8100/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{
    "model": "llmd-small",
    "messages": [{"role": "user", "content": "Hello from small tier"}]
  }'

# Test coding tier (should use laptop GPU worker)
curl -X POST http://192.168.2.50:8100/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{
    "model": "llmd-coding",
    "messages": [{"role": "user", "content": "Write Python factorial function"}]
  }'
```

**Expected Behavior**:
- ✅ Micro tier: Slow response from RPi5 CPU (~1-2 tok/s)
- ✅ Small tier: Fast response from laptop GPU (~10-30 tok/s)
- ✅ Coding tier: Fast response from laptop GPU (~5-15 tok/s)

### Step 4.4: Monitor Logs

**On RPi5** (orchestrator logs):
```bash
docker logs -f fluxibri-orchestrator-1 | grep "worker_selection"
# Should show worker IPs (192.168.2.50 for micro, 192.168.2.109 for small/big)
```

**On Laptop** (worker logs):
```bash
docker logs -f fluxibri-worker_small-1
docker logs -f fluxibri-worker_big-1
# Should show inference requests coming from orchestrator
```

---

## Troubleshooting

### Issue: Workers Not Registering

**Symptoms**: `./fluxibri nodes list` shows only RPi5 worker

**Diagnosis**:
```bash
# On Laptop: Check worker container status
docker compose ps

# Check worker logs for registration errors
docker logs fluxibri-worker_small-1 | grep "registry"

# Test Redis connectivity from laptop
docker run --rm redis:7 redis-cli -h 192.168.2.50 -p 6379 -a fluxibri_multinode_2025 PING
```

**Fixes**:
1. **Firewall blocking**: Ensure port 6379 open on RPi5 firewall
2. **Wrong password**: Verify `REDIS_PASSWORD` matches in both `.env.local` files
3. **Network unreachable**: Check `ping 192.168.2.50` works from laptop
4. **TLS mismatch**: Verify `ca.crt`, `worker.crt`, `worker.key` copied correctly

### Issue: TLS Handshake Failures

**Symptoms**: `transport: authentication handshake failed: tls: first record does not look like a TLS handshake`

**Diagnosis**:
```bash
# Check certificate SANs include both IPs
openssl x509 -in certs/orchestrator.crt -noout -text | grep "DNS:\|IP:"
# Should include: IP:192.168.2.50, IP:192.168.2.109

# Verify TLS environment variables set
grep INSECURE .env.local
# All should be =0 (TLS enabled)
```

**Fixes**:
1. **Regenerate certificates** with correct SANs:
   ```bash
   ./scripts/setup_tls.sh --hosts "orchestrator.local,192.168.2.50,192.168.2.109,retriever.local,worker.local"
   ```
2. **Copy certificates** to laptop again
3. **Restart services** on both machines

### Issue: Slow Inference from Laptop GPU Worker

**Symptoms**: Small/Big tier as slow as micro tier

**Diagnosis**:
```bash
# On Laptop: Check if GPU layers are offloaded
docker logs fluxibri-worker_small-1 | grep "n_gpu_layers"
# Expected: n_gpu_layers = -1 (or positive number)

# Check GPU available
vulkaninfo | grep deviceName
# Or: clinfo | grep "Device Name"
```

**Fixes**:
1. **Enable GPU in `.env.local`**:
   ```bash
   echo "GGML_USE_VULKAN=1" >> .env.local
   echo "LLAMA_N_GPU_LAYERS=-1" >> .env.local
   ```
2. **Rebuild workers**:
   ```bash
   docker buildx bake -f deploy/config/docker-bake.hcl worker_small --push --no-cache
   docker compose up -d --force-recreate worker_small
   ```

### Issue: "Connection Refused" from Orchestrator

**Symptoms**: Workers register but orchestrator can't connect to them

**Diagnosis**:
```bash
# On RPi5: Test gRPC connection to laptop worker
grpcurl -plaintext -d '{}' 192.168.2.109:8082 health.Health/Check
```

**Fixes**:
1. **Check worker advertise address**:
   ```bash
   grep WORKER_SMALL_ADDR .env.local
   # Should be: WORKER_SMALL_ADDR=192.168.2.109:8082
   ```
2. **Check firewall on laptop** allows incoming on ports 8082-8083
3. **Verify worker containers running**:
   ```bash
   docker ps | grep worker
   ```

### Issue: Models Not Found

**Symptoms**: Workers fail with "model file not found"

**Diagnosis**:
```bash
# On Laptop: Check model files exist
ls -lh ~/fluxibri-models/
```

**Fixes**:
1. **Download models on laptop**:
   ```bash
   ./scripts/quickstart.sh --prepare-only
   ```
2. **Or mount NFS share** from RPi5:
   ```bash
   sudo mkdir -p /mnt/rpi5-models
   sudo mount -t nfs 192.168.2.50:/home/pi/fluxibri-models /mnt/rpi5-models
   echo "MODEL_CACHE=/mnt/rpi5-models" >> .env.local
   ```

---

## Performance Optimization

### Raspberry Pi 5 Tuning

**Maximize CPU performance**:
```bash
# On RPi5: Set CPU governor to performance
echo performance | sudo tee /sys/devices/system/cpu/cpu*/cpufreq/scaling_governor

# Verify
cat /sys/devices/system/cpu/cpu0/cpufreq/scaling_governor
# Expected: performance
```

**Monitor temperature**:
```bash
# Install vcgencmd
vcgencmd measure_temp

# Expect: temp=60-70°C under load (with active cooling)
# Throttling starts at 80°C
```

### Laptop GPU Tuning

**Vulkan optimization** (Intel/AMD/NVIDIA):
```bash
# Check Vulkan layers available
vulkaninfo | grep -A 5 "VkLayerProperties"

# Enable GPU power management
echo "LLAMA_VULKAN_DEVICE=0" >> .env.local  # Use first GPU
```

**OpenCL optimization** (AMD):
```bash
# Check OpenCL devices
clinfo | grep "Device Name"

# Enable all compute units
echo "GGML_OPENCL_DEVICE=0" >> .env.local
```

### Network Optimization

**Reduce gRPC latency**:
```bash
# On both machines: Increase TCP buffer sizes
sudo sysctl -w net.core.rmem_max=16777216
sudo sysctl -w net.core.wmem_max=16777216
sudo sysctl -w net.ipv4.tcp_rmem='4096 87380 16777216'
sudo sysctl -w net.ipv4.tcp_wmem='4096 65536 16777216'

# Make permanent
echo "net.core.rmem_max=16777216" | sudo tee -a /etc/sysctl.conf
echo "net.core.wmem_max=16777216" | sudo tee -a /etc/sysctl.conf
sudo sysctl -p
```

---

## Maintenance

### Updating Models

**On RPi5** (coordinator):
```bash
cd ~/fluxibri_core
./scripts/download_models.sh qwen2.5:7b
docker restart fluxibri-ollama-1
```

**On Laptop** (worker):
```bash
cd ~/fluxibri_core
./scripts/download_models.sh command-r:35b-instruct
docker restart fluxibri-worker_small-1
```

### Updating Fluxibri Code

**On both machines**:
```bash
cd ~/fluxibri_core
git pull origin main
./scripts/quickstart.sh --force-build --prebuild-all
docker compose down
docker compose up -d
```

### Monitoring Multi-Node Health

**Create health check script**:
```bash
#!/bin/bash
# health_check.sh - Run on RPi5

echo "=== Fluxibri Multi-Node Health Check ==="
echo ""

echo "1. Redis Status:"
docker exec fluxibri-redis-1 redis-cli -a fluxibri_multinode_2025 PING
echo ""

echo "2. Registered Workers:"
./fluxibri nodes list
echo ""

echo "3. Active Connections:"
docker exec fluxibri-redis-1 redis-cli -a fluxibri_multinode_2025 CLIENT LIST | grep -c "192.168.2.109"
echo "Laptop worker connections: $?"
echo ""

echo "4. Service Status (RPi5):"
docker compose ps
echo ""

echo "5. System Resources (RPi5):"
vcgencmd measure_temp
free -h | grep Mem
df -h / | tail -1
echo ""

echo "=== Health Check Complete ==="
```

---

## Next Steps

1. **Add 2nd Raspberry Pi 5**:
   - Assign IP `192.168.2.51`
   - Copy `.env.local` from first RPi5
   - Update `WORKER_MICRO_ADDR=192.168.2.51:8081`
   - Deploy as additional worker node

2. **Configure Open Web UI**:
   - Point to RPi5 API: `http://192.168.2.50:8100`
   - Access from any device on LAN
   - See: `docs/2_how-to/deploy/OPEN_WEBUI_KubeAI_Configuration.md`

3. **Enable Monitoring**:
   - Deploy Prometheus on RPi5
   - Deploy Grafana on RPi5
   - Configure dashboards for multi-node metrics

4. **Implement Load Balancing**:
   - Configure tier routing preferences
   - Set energy budgets for renewable-aware scheduling
   - Enable worker affinity for session persistence

---

## References

- **Raspberry Pi 5 System Setup**: `docs/2_how-to/deploy/Raspberry_Pi_5_Setup.md`
- **Multi-Node Architecture**: `docs/4_explanation/architecture/Multinode_Architecture.md`
- **Configuration Pattern**: `docs/2_how-to/guides/Config_Pattern_Comparison.md`
- **TLS Setup**: `scripts/ops/setup_tls.sh`
- **Service Registry**: `pkg/registry/service_registry.go`
