---
title: "Fluxibri Self-Service Deployment"
summary: Free, open-source DIY deployment for Kubernetes-savvy teams
updated: 2025-11-29
---

# Fluxibri Self-Service Deployment

**For**: IT teams with Kubernetes expertise who want full control
**Deliverables**: You deploy and maintain everything yourself
**Timeline**: 5-7 days (depending on infrastructure readiness)
**Pricing**: €0 (100% open source, Apache 2.0 + MIT licenses)

---

## 📋 Overview

The **Self-Service** deployment model is for teams who want to **deploy and maintain Fluxibri themselves** without external consulting. This is the **free, open-source** option where you have complete control and ownership.

**What You Get**:
- Full access to source code and deployment scripts
- Comprehensive installation guides (step-by-step)
- Pre-configured Helm charts and Kubernetes manifests
- Community support (GitHub Discussions, Discord)
- Regular updates and security patches

**What You Bring**:
- Kubernetes expertise (kubectl, Helm, troubleshooting)
- Infrastructure (servers with GPUs, network, storage)
- Time to learn and maintain the system

**Ideal for**:
- DevOps teams with K8s/container experience
- Organizations with technical staff who want to learn
- Budget-conscious projects (€0 consulting fees)
- Contributors who want to extend Fluxibri

---

## 🎯 Prerequisites

### Technical Skills Required

**Must-have**:
- ✅ Kubernetes basics (kubectl, pods, services, namespaces)
- ✅ YAML editing and debugging
- ✅ Linux command line (SSH, systemd, networking)
- ✅ Git basics (clone, pull, branches)

**Strongly recommended**:
- ✅ Helm chart customization
- ✅ Kubernetes troubleshooting (logs, events, describe)
- ✅ Docker/container debugging
- ✅ Network troubleshooting (DNS, firewall, routing)
- ✅ Storage concepts (PersistentVolumes, NFS, Ceph)

**Nice to have**:
- Prometheus/Grafana experience
- GPU configuration (NVIDIA drivers, device plugin)
- Python basics (for custom energy policies)
- Experience with AI/ML workflows

### Infrastructure Requirements – Work With What You Have

Fluxibri ist für **heterogene, gebrauchte und vorhandene Hardware** optimiert. Wähle die Option, die zu deinem Bestand passt:

**Option A: Vorhandene Hardware nutzen (empfohlen)**
- Starte mit einer Bestandsaufnahme: `./scripts/assess-infrastructure.sh`
- Typische Mischungen, die sofort funktionieren:
  - ✅ 2-3 ältere Gaming-PCs (RTX 2060/3060/1080 Ti)
  - ✅ 1x Server ohne GPU + 1x Workstation mit GPU
  - ✅ Mix aus NVIDIA + AMD GPUs (Cascade-Routing)
  - ✅ CPU-only + einzelne GPU (Micro/Small/Big-Tiers)
- Erwartung: **3-10 gleichzeitige Nutzer** je nach Mix, Kosten: **€0** zusätzlich

**Option B: Gebraucht kaufen (budgetfreundlich)**
- €500-1.000: **1x RTX 3090 24GB** (80-100 tokens/sec) → 3-5 Nutzer
- €1.000-2.500: **2x T4 16GB + 1x RTX 3060 12GB (INT4)** → 8-15 Nutzer, 40-60 tokens/sec kombiniert
- €5.000-10.000: **1x A100 40GB (gebraucht)** → 10-30 Nutzer, 55-130 tokens/sec

**Option C: Neu kaufen (nur wenn nötig)**
- RTX 5090 32GB (~213 tokens/sec) oder A100 80GB (130-793 tokens/sec)
- Für denselben Preis oft bessere Performance durch mehrere gebrauchte GPUs (Cascade)

**GPU-Mix Beispiele (Streaming, 7B-14B, Cascade 80/20)**

| Mix | Tokens/Sek gesamt | Gleichzeitige Nutzer | Kosten (gebraucht) |
|-----|-------------------|----------------------|--------------------|
| 1x T4 16GB | ~10 | 3-5 (INT4 + Cascade) | €500-800 |
| 2x T4 16GB + 1x RTX 3060 12GB | 40-60 | 8-15 | €1.400-1.900 |
| 1x RTX 3090 24GB | 80-100 | 5-10 | €800-1.000 |
| 1x A100 40GB | 55-130 | 10-30 | €8.000-12.000 |

**T4 16GB – so nutzt du ihn richtig (statt Warning):**
- INT4-Quantisierung (7B ≈ 5GB VRAM) → Platz für größeren Kontext
- Cascade-Routing: T4 für „small“, bessere GPU oder Petals für „big“
- Energieeffizient: ~70W, ideal als „Daytime GPU“ mit Solar

**VRAM Formel**: `VRAM = (Parameters × 2 bytes) × 1.2`
- 7B FP16: ~17 GB
- 7B INT4: ~4.2 GB (≈10-15% Qualitätsverlust)

**Kernanforderungen**:
- 1-3+ Nodes (K3s/K8s), 16-32+ GB RAM je nach Mix
- SSD-Speicher (≥500 GB empfohlen), Gigabit-Netz
- S3-kompatibler Storage (MinIO, Ceph)

**Software**:
- Kubernetes cluster: K3s, RKE2, or vanilla K8s
  - Version 1.28+ recommended
  - NVIDIA GPU Operator installed (if using GPUs)
- Helm 3.x
- kubectl configured with cluster-admin access
- Git

---

## 🚀 Quick Start

### 1. Clone Repository

```bash
git clone https://github.com/fluxibri/fluxibri_core.git
cd fluxibri_core/products/self-service
```

### 2. Assess Your Infrastructure

```bash
./scripts/assess-infrastructure.sh
```

**Output**: Report showing:
- Kubernetes version and health
- GPU detection (NVIDIA, AMD, Intel)
- Storage classes available
- Network plugins (CNI)
- Recommendations for your setup

### 3. Follow Installation Guide

See [installation-guide/](./installation-guide/) for step-by-step instructions:

1. **[Planning](./installation-guide/01-planning.md)** - Size hardware, plan network
2. **[Preparation](./installation-guide/02-preparation.md)** - Provision nodes, base config
3. **[Kubernetes Setup](./installation-guide/03-kubernetes.md)** - Deploy K3s cluster
4. **[Fluxibri Installation](./installation-guide/04-fluxibri.md)** - Deploy core services
5. **[Applications](./installation-guide/05-applications.md)** - Install Open WebUI, n8n, etc.
6. **[Validation](./installation-guide/06-validation.md)** - Test and verify system

### 4. Deploy with Scripts

Automated deployment:

```bash
# Step 1: Setup cluster
./scripts/setup-cluster.sh

# Step 2: Deploy Fluxibri core
./scripts/deploy-fluxibri.sh

# Step 3: Install applications (interactive)
./scripts/install-applications.sh

# Step 4: Validate installation
./scripts/validate-installation.sh
```

### 5. Access Applications

- **Open WebUI (Chat)**: `https://chat.yourdomain.com`
- **Grafana (Monitoring)**: `https://grafana.yourdomain.com`
- **Fluxibri API**: `http://api.yourdomain.com/v1/models`

**Credentials**: Set during deployment (stored in Kubernetes secrets)

---

## 📚 Directory Structure

```
self-service/
├── installation-guide/    # Step-by-step guides (01-06)
├── scripts/               # Automation scripts
│   ├── assess-infrastructure.sh
│   ├── setup-cluster.sh
│   ├── deploy-fluxibri.sh
│   ├── install-applications.sh
│   └── validate-installation.sh
├── configs/               # Configuration templates
│   ├── k8s-manifests/
│   ├── helm-values/
│   ├── ingress/
│   └── monitoring/
├── validation/            # Validation tools
│   ├── test-api-compatibility.sh
│   ├── test-model-quality.sh
│   ├── test-load.sh
│   └── test-failover.sh
└── README.md              # This file
```

---

## 🔧 Customization

### Configuration Templates

In [configs/](./configs/), customize:

- **Helm values**: Adjust resource limits, replicas, ingress
- **Kubernetes manifests**: Network policies, RBAC, secrets
- **Monitoring dashboards**: Pre-configured Grafana dashboards
- **Energy policies**: Custom solar/battery schedules

### Example: Custom Model Configuration

```yaml
# configs/models/custom-model.yaml
apiVersion: kubeai.org/v1
kind: Model
metadata:
  name: my-custom-model
  namespace: kubeai
spec:
  url: hf://myorg/my-model
  engine: vLLM
  resourceProfile: nvidia-gpu:2  # Use 2 GPUs
  minReplicas: 1
  maxReplicas: 5
  autoscaling:
    enabled: true
    targetQueueDepth: 5
```

Apply: `kubectl apply -f configs/models/custom-model.yaml`

---

## 🛠️ Troubleshooting

### Common Issues

**Issue 1: "GPUs not detected"**

```bash
# Check GPU Operator status
kubectl get pods -n gpu-operator

# Verify nodes have GPU capacity
kubectl get nodes -o jsonpath='{range .items[*]}{.metadata.name}{"\t"}{.status.capacity.nvidia\.com/gpu}{"\n"}{end}'

# Re-install GPU Operator if needed
helm uninstall gpu-operator -n gpu-operator
helm install gpu-operator nvidia/gpu-operator -n gpu-operator --create-namespace
```

**Issue 2: "Models not loading"**

```bash
# Check model pod status
kubectl get pods -n kubeai -l model=qwen-2.5-7b

# Check logs
kubectl logs -n kubeai -l model=qwen-2.5-7b --tail=100

# Common fix: Increase timeout
kubectl patch model qwen-2.5-7b -n kubeai --type=merge -p '{"spec":{"startupTimeout":"20m"}}'
```

**Issue 3: "Ingress returns 502 Bad Gateway"**

```bash
# Check service endpoints
kubectl get endpoints -n fluxibri

# Test internal connectivity
kubectl run curl --image=curlimages/curl -it --rm -- curl http://fluxibri-api.fluxibri.svc:8000/health

# Check ingress logs
kubectl logs -n traefik -l app=traefik
```

See [troubleshooting.md](./troubleshooting.md) for comprehensive guide.

---

## 🆘 Getting Help

### Community Support (Free)

- **GitHub Discussions**: [https://github.com/fluxibri/fluxibri_core/discussions](https://github.com/fluxibri/fluxibri_core/discussions)
- **Discord**: [https://discord.gg/fluxibri](https://discord.gg/fluxibri)
- **GitHub Issues**: [https://github.com/fluxibri/fluxibri_core/issues](https://github.com/fluxibri/fluxibri_core/issues)

**Response time**: Best-effort (usually 24-48 hours)

### Upgrade to Paid Support

If you're stuck or need faster help:

- **[Assisted Setup](../assisted-setup/README.md)**: €5,600 - €9,800 (remote guidance)
- **[Turnkey](../turnkey/README.md)**: €15,000 - €50,000+ (fully managed)
- **Ad-hoc Consulting**: €150/hour (minimum 2 hours)

---

## 📊 Deployment Timeline

Typical timeline for self-service deployment:

| Phase | Duration | Tasks |
|-------|----------|-------|
| **Planning** | 1-2 days | Size hardware, plan network, define use cases |
| **Kubernetes Setup** | 1 day | Deploy K3s, install GPU support, configure storage |
| **Fluxibri Core** | 1 day | Deploy KubeAI, model servers, API orchestrator |
| **Applications** | 1-2 days | Install Open WebUI, n8n, ComfyUI, configure SSO |
| **Monitoring** | 0.5 day | Deploy Prometheus/Grafana, import dashboards |
| **Validation** | 1 day | Run test suite, load testing, security hardening |

**Total**: 5-7 days (assumes existing infrastructure + Kubernetes experience)

---

## 🎯 Example Use Cases (Research-Validated)

### Use Case 1: Personal/Small Team (3-5 users)

**Hardware**: 1 node (32 GB RAM, NVIDIA RTX 5090 32GB or RTX 4090 24GB)

**Deployment**:
```bash
# Single-node K3s
curl -sfL https://get.k3s.io | sh -

# Deploy Fluxibri + Open WebUI (7B model INT4 quantization)
helm install fluxibri ./deploy/k3s/fluxibri/ \
  --set models.defaultPrecision=int4
helm install open-webui fluxibri/open-webui
```

**Performance**:
- RTX 5090: 213 tokens/sec → 5-7 concurrent users
- RTX 4090: 100-150 tokens/sec → 3-5 concurrent users
- Latency: P95 < 2 seconds with streaming

**Cost**: €2,000 hardware (one-time) vs. €200/month ChatGPT Team = **payback in 10 months**

**Source**: [RTX 5090 benchmarks 2025](https://localllm.in/blog/best-gpus-llm-inference-2025)

---

### Use Case 2: Team/Organization (10-30 users, RAG)

**Hardware**: 3 nodes (64 GB RAM, 1x A100 80GB on worker node)

**Deployment**:
```bash
# 3-node cluster + RAG + cascade routing
helm install fluxibri ./deploy/k3s/fluxibri/ \
  --set warp-core.enabled=true \
  --set cascade.enabled=true \
  --set models.tiers="7b,14b,70b"
kubectl apply -f configs/models/cascade-3-tier.yaml
```

**Performance**:
- A100 80GB: 130 tokens/sec total → 10-30 concurrent users
- Cascade routing: 80% queries → 7B (fast), 20% → 70B (smart)
- RAG latency: P95 < 2.5 seconds (retrieval + generation)

**Cost**: €20,000 hardware (A100 used) vs. €2,000/month enterprise AI = **payback in 10 months**

**Source**: [vLLM A100 benchmarks](https://www.databasemart.com/blog/vllm-gpu-benchmark-a100-80gb)

### Use Case 3: Research Lab (Solar-powered)

**Hardware**: 5 nodes (AMD GPUs, 50kWp solar)

**Deployment**:
```bash
# Energy-aware scheduler
helm install fluxibri ./deploy/k3s/fluxibri/ \
  --set energy-scheduler.enabled=true \
  --set energy-scheduler.solar-api=http://solar-monitor/api
```

**Result**: 60% workloads run on solar, 15-50% emissions reduction

---

## 🎁 Contribute & Get Discounts

**Earn 10-20% consulting discounts** by contributing:

- **Code**: New features, bug fixes
- **Docs**: Improve guides, translations
- **Integrations**: New applications
- **Case studies**: Share your deployment

See [CONTRIBUTING.md](../../CONTRIBUTING.md) for details.

---

## 🔗 Related Resources

- **[Assisted Setup](../assisted-setup/README.md)**: Upgrade to remote guidance
- **[Turnkey](../turnkey/README.md)**: Fully managed deployment
- **[Energy Scheduler](../energy-scheduler/README.md)**: Carbon-aware scheduling
- **[Architecture Docs](../../docs/1_architecture/)**: Technical deep-dive
- **[Integration Guides](../../integrations/)**: Open WebUI, n8n, ComfyUI, SearXNG
- **[Gap Analysis](../../GAP_ANALYSIS_RESULTS.md)**: Product roadmap
- **[Research Summary](../../docs/5_development/RESEARCH_SUMMARY_2025.md)**: Academic validation

---

## 📞 Contact

**Community**:
💬 [GitHub Discussions](https://github.com/fluxibri/fluxibri_core/discussions)
💬 [Discord](https://discord.gg/fluxibri)

**Commercial Support**:
📧 Email: support@fluxibri.com
📅 Book consultation: [calendly.com/fluxibri](https://calendly.com/fluxibri)

---

**Sovereign, Sustainable, Distributed AI - in your hands.** 🚀

---

*Last updated: 2025-11-29*
*Questions or corrections? Open an issue at [github.com/fluxibri/fluxibri_core](https://github.com/fluxibri/fluxibri_core/issues)*
