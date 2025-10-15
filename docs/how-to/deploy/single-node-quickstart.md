---
title: "Single Node Quick Setup"
summary: "Get Fluxibri running on a single machine - step-by-step setup"
importance: 9
updated: 2025-10-15
review:
  needed: true
  tags:
    - quickstart_ref
    - docker_compose
  summary: "Prefer TUI for stack control; move docker-compose examples to Advanced Ops and link from here."
---

# Single Node Quick Setup

*Get a working Fluxibri instance on one machine in under 30 minutes*

This guide gets you from zero to a functioning Fluxibri system. Perfect for evaluation, development, or small-scale deployment.

## Prerequisites

- **Hardware**: Linux machine with 16GB+ RAM, modern x86-64 or ARM64 CPU
- **OS**: Ubuntu 22.04+ (recommended), CentOS/RHEL 8+, or Debian 11+
- **Network**: Internet connection for downloading models and dependencies
- **Storage**: 20GB+ free disk space for models and data

## What You'll Have

By the end, you'll have:
- ✅ Orchestrator running with web interface
- ✅ LLM workers (micro/pico tiers) loaded and ready
- ✅ Warp-Core vector search operational
- ✅ Voice services (optional) configured
- ✅ Monitoring dashboard with health metrics

## Step 1: Preparation

### 1.1 Install Dependencies

```bash:terminal
# Ubuntu/Debian
sudo apt update
sudo apt install -y git curl wget htop tmux python3 python3-pip

# CentOS/RHEL
sudo dnf install -y git curl wget htop tmux python3 python3-pip

# Verify installations
git --version
python3 --version
```

### 1.2 Clone Repository

```bash:terminal
git clone https://github.com/mfahsold/fluxibri_core.git ~/fluxibri
cd ~/fluxibri
```

### 1.3 Download Models and Data

```bash:terminal
# Download required models (this takes time on slow connections)
fluxibri download-models

# Or manually trigger the setup script
./scripts/quickstart.sh
```

## Step 2: Environment Configuration

### 2.1 Copy Example Environment

```bash:terminal
cp .env.example .env.local

# Edit for your hardware
nano .env.local
```

### 2.2 Essential Settings

**Key variables to verify**:

```bash
# Model settings (adjust based on your machine)
MICRO_MODEL_REPO=user/gemma-repo
MICRO_MODEL_PATH=${MODEL_CACHE}/gemma-3n.gguf

# Hardware settings (tune for your machine)
WORKER_THREADS=4
WORKER_MEMORY_GB=8

# Network settings (keep defaults for single node)
ORCHESTRATOR_HOST=localhost
ORCHESTRATOR_PORT=50051
```

### 2.3 Load Environment

```bash:terminal
source .env.local
```

## Step 3: Build System

### 3.1 Quick Build

```bash:terminal
# Build all components
make build

# Or use the dev stack (rebuilds automatically)
fluxibri devstack --build
```

**Expected Output:**
```
Building orchestrator...
Building micro worker...
Building pico worker...
✅ All binaries ready in ./build/
```

### 3.2 Verify Build

```bash:terminal
# Check binaries exist
ls -la build/
  -rwxr-xr-x 1 user user 45M Oct  9 22:15 fluxibri
  -rwxr-xr-x 1 user user 22M Oct  9 22:14 worker_micro
  -rwxr-xr-x 1 user user 18M Oct  9 22:14 worker_pico
```

## Step 4: Launch Services

### 4.1 Start Services

```bash:terminal
# Start in interactive TUI mode
fluxibri up

# Or headless mode
fluxibri up --non-interactive
```

**Wait for startup - this takes 2-5 minutes on first run.**

### 4.2 Monitor Startup

You'll see services starting:
- 🔄 Orchestrator starting on port 50051
- 🔄 Redis launching for session/cache storage
- 🔄 Micro worker loading Gemma model (~5GB)
- 🔄 Pico worker loading Phi model (~2GB)
- 🔄 Warp-Core indexing documents

## Step 5: Verify Installation

### 5.1 Health Check

```bash:terminal
fluxibri self-check

# Expected output:
✅ Orchestrator: Responsive on :50051
✅ Redis: Connected, ping 1ms
✅ Micro Worker: Model loaded, 7B parameters
✅ Pico Worker: Model loaded, 3B parameters
✅ Warp-Core: Index ready, 1.2K vectors
```

### 5.2 Test Query

```bash:terminal
fluxibri ask "What is Fluxibri?"

# You should get a thoughtful response about the system
```

### 5.3 Check Monitoring

```bash:terminal
# Open the health dashboard
fluxibri monitor

# Or check metrics
curl http://localhost:9090/metrics
```

## Step 6: Optional Enhancements

### 6.1 Voice Services

```bash:terminal
# Enable voice transcription
VOICE_ENABLED=true
VOICE_WEBRTC_ENABLED=true
fluxibri restart
```

Test voice: `fluxibri voice transcribe audio.wav`

### 6.2 Web Research

```bash:terminal
# Enable web search
WEB_RESEARCH_ENABLED=true
fluxibri ask "What's the latest on AI safety?"
```

### 6.3 GPU Acceleration

If you have a GPU:
```bash
# Enable GPU workers
GPU_ENABLED=true
WORKER_BIG_GPU=true
fluxibri devstack --build
```

## Troubleshooting

### Common Issues

**Docker not found:**
```bash
# Install Docker
curl -fsSL https://get.docker.com | sh
sudo usermod -aG docker $USER
```

**Models taking too long to download:**
```bash
# Use a mirror or faster connection
export MODEL_MIRROR=https://hf-mirror.com
```

**Port conflicts:**
```bash
# Change ports if needed
ORCHESTRATOR_PORT=50052
REDIS_PORT=6380
```

**Out of memory during model loading:**
```bash
# Use smaller models
WORKER_SMALL_THREADS=2
WORKER_MEMORY_GB=4
```

## Next Steps

🎉 **Your Fluxibri instance is ready!**

**Common next tasks:**
- [Configure Multi-Zone Cluster](multi-zone-cluster.md) - Scale across machines
- [Set up Monitoring](./monitor/health-dashboard.md) - Production observability
- [Tune Performance](./scale/memory-tuning.md) - Optimize for your workload

## Support

If you encounter issues:
1. Check the logs: `tail -f logs/fluxi.log`
2. Run diagnostics: `fluxibri doctor`
3. See troubleshooting docs: [Common Issues](./troubleshoot/startup-problems.md)

---

*For containerized deployment, see [Docker Compose Setup](docker-compose-guide.md)*</content>
