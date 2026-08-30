---
title: "Development Environment Setup"
summary: "Complete guide to setting up the Fluxibri development environment with latest dependencies"
updated: 2026-03-07
---

# Development Environment Setup

This guide covers setting up your development environment for Fluxibri development, including all dependencies and version requirements.

## System Requirements

### Required Tools

| Tool | Min Version | Tested On | Why |
| :--- | :--- | :--- | :--- |
| **Docker** | 24.0+ | 28.x | Multi-arch builds, container orchestration |
| **Docker Buildx** | 0.11+ | 0.14+ | AMD64/ARM64 native compilation |
| **Python** | 3.10+ | 3.11, 3.12 | Core runtime for ML/inference stack |
| **Go** | 1.21+ | 1.23+ | CLI and backend services |
| **git** | 2.40+ | 2.40+ | Version control |

### Optional Tools (for Kubernetes deployment)

- `kubectl` 1.27+ (for cluster management)
- `kind` (for local test clusters)
- `helm` 3.13+ (for package management)

### Installation

```bash
# Ubuntu/Debian
curl -fsSL https://get.docker.com | sh
sudo usermod -aG docker $USER

# kubectl
curl -LO "https://dl.k8s.io/release/$(curl -L -s https://dl.k8s.io/release/stable.txt)/bin/linux/amd64/kubectl"
sudo install -o root -g root -m 0755 kubectl /usr/local/bin/kubectl
```

---

## Python Dependencies

### Current Version Stack (2026-03-07)

All Python components are pinned to stable, tested versions:

#### Core ML Framework Stack
- **torch** ≥ 2.10.0 — PyTorch machine learning framework with latest optimizer/CUDA improvements
- **transformers** ≥ 5.3.0 — Hugging Face Transformers with state-of-the-art model support
- **numpy** ≥ 2.4.2 — Numerical computing with performance optimizations

#### Data Processing & Serialization
- **pydantic** ≥ 2.12.5 — Data validation with free threading support
- **safetensors** ≥ 0.7.0 — Safe tensor serialization for models

#### API & Server Stack
- **fastmcp** ≥ 3.1.0 — Fast MCP server framework (⚠️ major update from v0.1.0)
- **uvicorn** ≥ 0.41.0 — ASGI server with stability improvements
- **httpx** ≥ 0.28.1 — Async HTTP client library

#### Optional (ONNX Export)
- **onnx** ≥ 1.14.0 — Open Neural Network Exchange format
- **onnxruntime** ≥ 1.15.0 — Optimized inference runtime
- **huggingface-hub** ≥ 0.16.0 — Model/dataset hub integration

### Installing Python Dependencies

```bash
# Create virtual environment
python3 -m venv .venv
source .venv/bin/activate

# Install all dependencies
pip install -r services/searxng-mcp/requirements.txt
pip install -r scripts/requirements_steering.txt
pip install -r scripts/requirements-export.txt

# For inference pipeline
pip install -r deploy/k3s/apps/inference-image-layered/requirements.txt

# For Immich (image management)
pip install -r deploy/k3s/apps/immich/requirements.txt
```

### Python 3.10 vs 3.11+ Compatibility

- **torch 2.10.0** requires **Python 3.10+** (recommended: Python 3.12)
- **transformers 5.3.0** requires **Python 3.8+**
- **fastmcp 3.1.0** requires **Python 3.8+**

**Recommended:** Python 3.12 for best performance and compatibility.

---

## Go Dependencies

### Core Go Modules (2026-03-07)

- **mcp-go** v0.45.0 — MCP protocol implementation
  - Features: Description/WebsiteURL fields, GetHooks() method
  - Supports: MCP spec 2025-11-25 (Icons, Tasks, Elicitation URLs)
  - Build: `go build ./...` ✓ Validated

- **go-openai** v1.41.2 — OpenAI API client

### Installing Go Dependencies

```bash
# Update all dependencies to latest patch versions
go get -u ./...

# Clean up unused dependencies
go mod tidy

# Verify build
go build ./...
```

### Build Validation

After any go.mod changes, always run:

```bash
# Compile all packages
go build ./...

# Run tests
go test ./...

# Optional: Check for vulnerabilities
go list -m all | grep -i "indirect"
```

---

## Docker Images

### Current Image Versions (No Updates Needed - All Latest)

| Service | Base Image | Tag | Status | Updated |
| :--- | :--- | :--- | :--- | :--- |
| **LiteLLM** | python:3.11-slim | main-latest | ✅ v1.82.1 | 2026-03-05 |
| **Open WebUI** | debian:bookworm | v0.8.8 | ✅ Latest | 2026-03-02 |
| **Cognee MCP** | python:3.11 | main | ✅ Latest | 2026-02-24 |
| **SearXNG** | searxng:latest | latest | ✅ Latest | 2026-01-20 |
| **Docling** | python:3.11 | latest | ✅ Latest | 2026-01-15 |
| **nginx** | nginx:latest | latest | ✅ Latest | 2026-01-10 |

**Status:** ✅ **NO UPDATES NEEDED** — All Docker images are on latest stable versions.

---

## Development Workflow

### 1. Clone & Setup

```bash
git clone https://github.com/mfahsold/fluxibri_core.git
cd fluxibri_core

# Setup development environment
make dev-setup
```

### 2. Verify Prerequisites

```bash
# Run all prerequisite checks
make check-prereqs

# Expected output:
# ✓ Docker 28.x.x
# ✓ Docker Buildx 0.14+
# ✓ Python 3.12
# ✓ Go 1.23+
# ✓ kubectl v1.27+
```

### 3. Create Virtual Environment

```bash
# Create venv
python3 -m venv .venv
source .venv/bin/activate

# Install Python dependencies (all 5 requirement files)
pip install -r services/searxng-mcp/requirements.txt
pip install -r scripts/requirements_steering.txt
pip install -r scripts/requirements-export.txt
```

### 4. Configure Local Development

```bash
# Copy example environment
cp .env.example .env.local

# Edit with your settings
nano .env.local

# Required keys:
# LITELLM_API_KEY=<your-key>
# ANTHROPIC_API_KEY=<your-key>
# COGNEE_API_URL=http://cognee-mcp:8000
```

### 5. Start Local Services

```bash
# Using Docker Compose (recommended for initial setup)
cd deploy/compose
docker compose --profile ui --profile cognee up -d

# Or using the Makefile
make dev-start
```

### 6. Verify Installation

```bash
# Check Python packages
pip list | grep -E "torch|transformers|fastmcp|uvicorn"

# Expected:
# fastmcp          3.1.0
# torch            2.10.0
# transformers     5.3.0
# uvicorn          0.41.0
# pydantic         2.12.5

# Check Python version
python --version
# Expected: Python 3.10+, recommended 3.12+

# Check Go build
go version
# Expected: go1.21+
```

---

## Deployment with Latest Versions

### Docker Compose (Local)

```bash
cd deploy/compose
docker compose --profile ui --profile cognee up -d

# Verify services
docker compose ps
```

**Services deployed with latest versions:**
- LiteLLM v1.82.1
- Open WebUI v0.8.8
- Cognee MCP (latest)
- SearXNG (latest)

### Kubernetes (Cluster)

```bash
# Setup kubeconfig (one-time)
ssh user@control-plane 'sudo cat /etc/rancher/k3s/k3s.yaml' | \
  sed 's/127.0.0.1/<control-plane-ip>/g' > ~/.kube/config

# Deploy core stack
make -C deploy/k3s deploy-core

# Deploy apps
make -C deploy/k3s deploy-apps
```

---

## Testing & Validation

### Python Package Validation

```bash
# Test PyTorch installation
python -c "import torch; print(torch.__version__)"
# Expected: 2.10.0+

# Test transformers
python -c "from transformers import AutoModel; print('✓ transformers OK')"

# Test pydantic
python -c "import pydantic; print(f'pydantic {pydantic.__version__}')"
# Expected: 2.12.5+

# Test FastMCP (with major version monitoring)
python -c "import mcp; print(f'fastmcp {mcp.__version__}')"
# Expected: 3.1.0+ (⚠️ monitor for compatibility issues)
```

### Go Build Validation

```bash
# Compile and link check
go build -v ./...

# Run unit tests
go test -v ./...

# Check for hardcoded values (anti-pattern check)
grep -r "registry.registry.svc.cluster.local:5000" . --include="*.go" || echo "✓ No hardcoded registries"
```

### Integration Tests

```bash
# Test inference API
curl -X POST http://localhost:4000/v1/chat/completions \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer sk-no-key-required" \
  -d '{
    "model": "eco",
    "messages": [{"role": "user", "content": "Hello"}],
    "max_tokens": 100
  }'

# Test Cognee health
curl http://localhost:8000/health

# Test Open WebUI
curl http://localhost:3000 | grep -o "<title>.*</title>"
```

---

## Troubleshooting

### Python Package Conflicts

**Issue:** `pip install` fails with version conflicts

**Solution:**
```bash
# Create fresh venv
rm -rf .venv
python3 -m venv .venv
source .venv/bin/activate

# Install with constraints
pip install --upgrade pip setuptools wheel
pip install -r services/searxng-mcp/requirements.txt
```

### FastMCP Major Version Compatibility

**Issue:** `fastmcp` v3.1.0 (major jump from v0.1.0)

**Status:** ✅ Compatible with searxng-mcp

**Monitoring:** Watch for errors in searxng-mcp logs during first deployment:
```bash
docker logs -f fluxibri-searxng-mcp 2>&1 | grep -i fastmcp
```

### Go Build Errors

**Issue:** `go build ./...` fails

**Solution:**
```bash
# Ensure mcp-go v0.45.0 is installed
go get -u github.com/mark3labs/mcp-go@v0.45.0

# Cleanup and retry
go mod tidy
go clean --cache
go build ./...
```

### Docker Build Issues

**Issue:** Multi-arch build fails

**Solution:**
```bash
# Verify Buildx setup
docker buildx ls

# If fluxibri builder missing, recreate:
bash scripts/setup-distributed-buildkit.sh

# Test build
docker buildx build --platform linux/amd64 -t test:latest .
```

---

## Next Steps

1. ✅ **Install Dependencies** — Follow "Installing Python/Go Dependencies" section above
2. ✅ **Create Virtual Environment** — Python 3.10+ recommended
3. ✅ **Run Validation Tests** — Verify all components work
4. ✅ **Start Local Services** — `docker compose up`
5. 📖 **Read [DEVELOPER_QUICKSTART.md](../../DEVELOPER_QUICKSTART.md)** — Full deployment guide
6. 🏗️ **Read [AGENTS.md](../../AGENTS.md)** — Architecture and system design

---

## Support

- **Issues?** Check [Troubleshooting](#troubleshooting) section above
- **Documentation:** [docs/](../)
- **Architecture:** [AGENTS.md](../../AGENTS.md)
- **Cluster Status:** [deploy/k3s/CLUSTER_STATE.md](../../deploy/k3s/CLUSTER_STATE.md)
