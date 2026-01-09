---
title: "Setup Workflow Selection"
updated: 2026-01-09
---

# Setup Workflow Selection

*Decision tree to choose the right Fluxibri setup path for your
operational context*

This guide helps deployment engineers and operations teams choose the
optimal setup workflow based on their specific requirements and
constraints. Use this when you need to determine the best path to get
Fluxibri running in a production environment.

# # Quick Start Assessment (30 seconds)

**"What's your primary setup goal?"**

# ## Option 1: Evaluation/Demo (5 minutes)

**→ Quickstart Script Workflow**

**Characteristics:** - Trial deployment, evaluation, or demo -
Development experiments, proof-of-concept - Non-production use cases

**Command:**

``` bash
bash scripts/quickstart.sh
./fluxibri up
```

**Delivers:** - ✅ Automated dependency setup - ✅ Model downloads and
configuration - ✅ Open-source backend (Llama.cpp) - ✅ One-command TUI
launch

------------------------------------------------------------------------

# # Structured Setup Selection

# ## Step 1: Environment Type

**Are you setting up on a personal/development machine?**

**Yes** → **[Local Development Setup](#local-development-setup)** -
Development workflow, code modifications - Full stack with live
reloading

**No** → **[Production/Infrastructure
Setup](#production-infrastructure-setup)** - Multi-user deployment,
production use - Scalable, monitored, containerized

------------------------------------------------------------------------

# # Local Development Setup

# ## Question: Code Modification Intent

**Do you plan to modify Fluxibri source code?**

**Yes, Active Development** → **Development Mode**

``` bash
# Live-reload development stack
./fluxibri devstack --build

# Full development workflow
./fluxibri build
./fluxibri up --non-interactive
```

**Features:** - Live code reloading - Verbose debugging - Test suite
integration - Full trace logging

**No, Runtime Only** → **Local Runtime Mode**

``` bash
# Quick local installation
./fluxibri up

# Custom backend configuration
FLUXIBRI_BACKEND=llama ./fluxibri up
```

**Features:** - Minimal dependencies - Self-contained operation -
Standard configurations

------------------------------------------------------------------------

# ## Question: Distributed Requirements

**Do you need multiple machines?**

**Yes** → **Multi-Node Cluster Setup**

``` bash
# Controller node
./fluxibri up --role controller

# Worker nodes
./fluxibri up --role workers --controller <controller-ip>
```

**No** → **Single-Node Operation**

``` bash
# All-in-one deployment
./fluxibri up
```

------------------------------------------------------------------------

# # Production Infrastructure Setup

# ## Step 2: Deployment Technology

**What's your infrastructure preference?**

# ### Docker Compose (Recommended)

``` bash
# Production containers with monitoring
./fluxibri build
docker compose -f deploy/compose/docker-compose.yml --profile monitoring up -d
```

**Benefits:** - ✅ Consistent environments - ✅ Orchestrated services -
✅ Built-in monitoring stack - ✅ Easy scaling and rollback

# ### Kubernetes Deployment

``` bash
# Enterprise container orchestration
./fluxibri build --push
helm install fluxibri ./deploy/k3s/fluxibri
```

**Benefits:** - ✅ Auto-scaling and load balancing - ✅ High
availability - ✅ Declarative configuration - ✅ Enterprise integration

# ### Binary-Only Installation

``` bash
# Minimal, direct binary deployment
./fluxibri build --binary-only

# Manual service orchestration
./orchestrator --config production.yaml &
./worker_micro --config production.yaml &
./worker_pico --config production.yaml &
```

**Benefits:** - ✅ Lowest resource overhead - ✅ Direct system
integration - ✅ Maximum performance - ✅ Custom orchestration

------------------------------------------------------------------------

# ## Step 3: Feature-Specific Overrides

**Do you need specialized features?**

# ### GPU Acceleration Required

``` bash
# Enable GPU backends
LLAMA_SERVER_IMAGE=ghcr.io/ggml-org/llama.cpp:server-cuda
./fluxibri up
```

# ### Voice Processing Required

``` bash
# Enable voice pipeline
VOICE_WEBRTC_ENABLED=true ./fluxibri up
```

# ### Web Research Required

``` bash
# Enable web search and retrieval
WEB_RESEARCH_ENABLED=true ./fluxibri up
```

------------------------------------------------------------------------

# # Troubleshooting Common Choices

# ## Issue: "Which backend should I use?"

**Decision Criteria:**

  -----------------------------------------------------------------------------------
  Backend     Performance   Resource Requirements Setup Complexity  Use Case
  ----------- ------------- --------------------- ----------------- -----------------
  llama.cpp   ⭐⭐⭐        Low                   Medium            General purpose,
                                                                    balanced

  ONNX        ⭐⭐⭐⭐      High                  High              Maximum
                                                                    performance

  BitNet      ⭐⭐⭐⭐⭐    Medium                Medium            Energy efficiency

  vLLM        ⭐⭐⭐⭐      Very High             High              GPU-accelerated
  -----------------------------------------------------------------------------------

**Recommended Path:**

``` bash
# Start with optimized defaults
./fluxibri up

# Test performance
fluxibri benchmark

# Switch backends as needed
FLUXIBRI_BACKEND=llamacpp ./fluxibri up
```

# ## Issue: "Port conflicts in setup"

**Common Conflicts:** - **6379** → Redis (session/storage) - **8080** →
Llama server backend - **50051** → Orchestrator gRPC - **9090** →
Prometheus metrics

**Resolution:**

``` bash
# Set alternative ports
echo "REDIS_PORT=6380" >> .env.local
echo "ORCHESTRATOR_PORT=50052" >> .env.local
echo "LLAMA_SERVER_HOST_PORT=8081" >> .env.local

# Verify configuration
./fluxibir config --validate
```

# ## Issue: "Setup fails with permission errors"

**Quick Fix:**

``` bash
# Fix script permissions
chmod +x scripts/*.sh
chmod +x fluxibri

# Run with sudo if needed (not recommended)
sudo -u $(whoami) ./fluxibri up
```

------------------------------------------------------------------------

# # Post-Setup Validation

# ## Health Verification (Required)

``` bash
# Comprehensive health check
./fluxibri self-check

# API connectivity test
curl -s http://localhost:50051/health

# Query test
./fluxibri ask "Health check query"
```

# # Configuration Templates

# ## Development Profile

Best for: Adding features, debugging issues

``` bash
echo "# Development Configuration" > .env.local
echo "LOG_LEVEL=debug" >> .env.local
echo "ENABLE_FLIGHT_RECORDER=1" >> .env.local
echo "WORKER_THREADS=1" >> .env.local
```

# ## Production Profile

Best for: Stable operation, user-facing deployment

``` bash
echo "# Production Configuration" > .env.local
echo "LOG_LEVEL=warn" >> .env.local
echo "ENERGY_MODE=efficient" >> .env.local
echo "MAX_MEMORY_GB=16" >> .env.local
```

# ## Resource-Constrained Profile

Best for: Raspberry Pi, edge devices

``` bashrc
echo "# Resource Constrained" > .env.local
echo "MICRO_MODEL_REPO=user/tiny-model" >> .env.local
echo "WORKER_MEMORY_GB=2" >> .env.local
echo "VECTOR_CACHE_SIZE=100" >> .env.local
```

------------------------------------------------------------------------

# # Monitoring Integration

# ## Setup Monitoring Alongside

``` bash
# With compose stack
docker compose --profile monitoring up -d

# Manual Prometheus setup
docker run -d -p 9090:9090 \
  -v $(pwd)/deploy/configs/prometheus.yml:/etc/prometheus/prometheus.yml \
  prom/prometheus

# Grafana dashboard
docker run -d -p 3000:3000 grafana/grafana
```

# ## Operational Dashboards

-   **Grafana**: http://localhost:3000
-   **Prometheus**: http://localhost:9090
-   **Fluxibri Health**: `./fluxibri monitor`

------------------------------------------------------------------------

# # Advanced Setup Patterns

# ## HA (High Availability) Setup

``` bash
# Multi-node orchestrator
# Node 1: Primary
./fluxibri up --cluster-primary

# Node 2: Replica
./fluxibri up --cluster-replica --cluster-primary-endpoint=node1:50051
```

# ## CI/CD Integration

``` bash
# Automated testing setup
./fluxibri build --test
./fluxibri up --headless
./fluxibri test --integration
```

# ## Custom Backend Integration

``` bash
# Use custom endpoint
echo "CUSTOM_BACKEND_ENDPOINT=http://my-backend:1234" >> .env.local
echo "FLUXIBRI_BACKEND=custom" >> .env.local
```

------------------------------------------------------------------------

*This selection guide routes you to the optimal setup path. For
implementation details, follow the specific guides linked for each
workflow.*`</content>`{=html}
