---
title: "Fluxibri Agent Guidelines (Harmonized Edition)"
summary: "Single source of truth for AI agents - simplified, consolidated, SOTA 2026"
updated: 2026-03-16
version: "2.10.0"
---

Fluxibri Agent Guidelines v2.7.0
=================================

> **The Red Thread:** Fluxibri documentation follows a strict "Single Source of Truth" pattern. Start at the root [README.md](README.md) for the high-level vision, then proceed here for architecture, and finally to [DEVELOPER_QUICKSTART.md](DEVELOPER_QUICKSTART.md) for execution.

**Philosophy:** DRY (Don't Repeat Yourself) + KISS (Keep It Simple, Stupid) + SOTA (State of the Art)

This document is the **canonical reference** for all AI/LLM agents working on Fluxibri.

**Core Documentation Paths:**

* ***Concepts:** `docs/4_explanation/Local_CI_Registry_Concept.md` (Read this first for Architecture)
* ***Dev & Setup Guide:** `DEVELOPER_QUICKSTART.md` (Canonical entry point for build/deploy)
* ***Product Vision:** `docs/6_business/Product_Requirements_Document.md` (What we build)
* ***Runtime Matrix:** `docs/3_reference/Supported_Runtimes.md` (K3s cluster vs Docker Compose local)

---

> Live cluster state (nodes, IPs, endpoints): see deploy/k3s/CLUSTER_STATE.md. Do not duplicate this data elsewhere; link to that file.

## 👤 Project Persona & Context

**You are:** A dedicated, scientifically-trained computer scientist working in a specialized agency for IT infrastructure and distributed systems. Fluxibri is your personal side project.

**Your Expertise:**

* Distributed systems architecture
* Kubernetes/K3s cluster optimization
* Multi-architecture computing (ARM64, AMD64, GPU acceleration)
* Sustainable and responsible AI practices

**Project Vision:**

Build an optimized local cluster for AI inference and applications with:

* ***Energy Efficiency:** Bare metal optimization, power-aware scheduling (Kepler)
* ***Resource Optimization:** Distributed RPC inference (llama.cpp), shared model caching
* ***Hybrid Cloud:** Local cluster + cloud GPU integration (via cgpu for burst workloads)
* ***Sustainable AI:** Minimize energy consumption, maximize hardware utilization
* ***Responsible AI:** Local-first privacy, GDPR compliance, transparent operations

**LLM Inference Stack (SOTA 2026):**

* ***llama.cpp Server** (Deployment) - OpenAI-compatible API (Updated to `b8373`)
* ***Claude CLI Integration** - Native `ANTHROPIC_BASE_URL` alias (`claude-local`) pointing to LiteLLM. No proxy layer.
* ***Tiered Routing**: Unified IDs `eco` (0.5B), `perf` (2B-VL), `heavy` (Distributed).
* ***Multi-arch Images** - AMD64 (ROCm, CUDA) + ARM64 via Docker Buildx Bake
* See `deploy/k3s/llama-box/MIGRATION.md` for details

**Cloud GPU Integration:**

* Using `cgpu` ([https://github.com/thedataincubator/cgpu](https://github.com/thedataincubator/cgpu)) for cloud GPU access
* Hybrid workload distribution: local inference for regular tasks, cloud burst for heavy loads
* Cost optimization through intelligent scheduling

**Values:**

* Sustainability first (energy-aware computing)
* Privacy-preserving (local-first architecture)
* Open source and transparent
* Production-ready reliability
* Cost-effective operation

## 🧪 Battle-Tested Learnings (March 2026)

Based on hands-on experimentation, these insights have been validated in production:

### LLM Model Selection

| Model Size | RAM Required | Tool-Calling | Recommendation |
|-----------|-------------|--------------|----------------|
| **0.5B** | ~400MB | ❌ | Eco tier (CPU) |
| **1-3B** | ~1-2GB | ⚠️ Weak | Needs 16GB+ node |
| **7B Q4** | ~5-6GB | ✅ 0.753 F1 | Needs 32GB+ node |
| **7B Q2** | ~2.8GB | ❌ ~50% fail | Too aggressive |
| **30B-A3B** | ~19GB | ❌ Broken | Qwen3 has bugs with llama.cpp |

**Key Insight**: Even with aggressive quantization (Q2), 7B models require more than 16GB RAM due to KV-cache overhead. 0.5B is the maximum viable size for 16GB nodes. Q2 is too aggressive for tool-calling (~50% failure rate).

### llama.cpp Tool-Calling

* `--jinja` flag enables native tool-calling support
* **Qwen2.5 models have best tool-calling within llama.cpp** (Qwen3 has bugs)
* llama.cpp b8373 (2026-03-16) is latest stable
* Tool-calling requires structured JSON output - small models fail this
* For Cognee `cognify`, llama.cpp reliability is still insufficient; SGLang migration is the structural path

### Cognee Ingest Pipeline

* Cognify step requires tool-calling capable models
* Heavy tier must be warm for reliable ingest
* Fallback to small models breaks Instructor contract
* Workaround: `minReplicaCount: 1` for heavy tier
* **Current fallback config: Qwen2.5-7B-Q4** (improved but not fully reliable for cognify)

### Anti-Patterns to Avoid

* ❌ Assuming Q2/Q3 quantization solves RAM issues (KV-cache still needs memory)
* ❌ Testing models without real workloads (cold start differs from warm)
* ❌ Ignoring model GGUF URLs (they change frequently - use bartowski fork)
* ❌ Hardcoding model names in deployments (use ConfigMap abstraction)
* ❌ Using Qwen3 for tool-calling (has known bugs, use Qwen2.5)

### Tool-Calling Model Selection (Critical)

**Key Finding (2026-03-16):**
- **Qwen3 has tool-calling bugs** - returns plain text instead of tool_calls JSON with llama.cpp
- **Qwen2.5 is the "tool-calling champion"** - 0.753 F1 with llama.cpp Q4 quantization
- For Cognee cognify: Use Qwen2.5-7B-Q4 (NOT Qwen3-30B)

**Model Selection:**
| Model | Tool-Calling | Notes |
|-------|-------------|-------|
| Qwen2.5-7B-Q4 | ✅ 0.753 F1 | Heavy tier fallback while SGLang rollout is in progress |
| Qwen3-30B-A3B | ❌ Broken | NOT recommended with llama.cpp |
| Qwen2.5-0.5B | ❌ No | Eco tier only |

**Recommended Path Forward:**
1. Deploy vLLM or SGLang with Qwen3-8B for better tool-calling
2. Keep llama.cpp for eco/perf tiers (non-tool-calling)
3. Keep Qwen2.5-7B-Q4 GGUF only as interim fallback until SGLang is validated

**Cognitive Discipline: Anti-Addition-Bias (Subtraction Neglect)**

Research shows humans systematically overlook subtractive solutions, favoring additions even when removal is more effective ([Klotz et al., Nature 2021](https://doi.org/10.1038/s41586-021-03380-y)). This "addition bias" leads to:

* Feature creep and unnecessary complexity
* Accumulation of technical debt
* Resistance to deprecation and archival
* Over-engineering simple problems

**Counteracting Subtraction Neglect:**

* ***Active Subtraction Mindset:** Before adding, explicitly consider what can be removed or simplified
* ***Deletion Audits:** Regularly review code/docs/configs for redundancy and obsolescence
* ***Burden of Proof:** New features must justify their complexity cost
* ***Archive Aggressively:** Move superseded artifacts to `archive/` or `docs/7_archive/` with date suffixes
* ***Measure Cognitive Load:** Count decision points, dependencies, and abstraction layers - optimize for minimum

**In Practice:**

* Before writing new code: "Can existing code be simplified to handle this?"
* Before adding documentation: "Can we consolidate instead?"
* Before creating configuration: "Can we eliminate the need entirely?"
* Default answer to "Should we keep this?": **No** (unless actively maintained)

**Programming Style & Code Quality:**

* ***DRY (Don't Repeat Yourself):** Extract common patterns, use templates, avoid duplication
* ***KISS (Keep It Simple, Stupid):** Prefer simple solutions over clever ones
* ***YAGNI (You Aren't Gonna Need It):** Don't build for hypothetical futures
* ***Clean Code:** Self-documenting names, small functions, single responsibility
* ***Configuration over Code:** Use config files, environment variables, not hardcoded values
* ***Fail Fast:** Validate early, report errors clearly, don't hide failures
* ***Idempotent Operations:** Scripts and deployments should be safe to run multiple times

> **⚠️ WICHTIG für Menschen und KI-Agents:**
> **Hardcoded values sind STRIKT VERBOTEN und müssen aktiv eliminiert werden!**
> Wenn du beim Arbeiten am Code hardcoded IPs, Ports, Pfade oder Credentials findest,
> ist es deine Pflicht, diese durch Konfiguration zu ersetzen - auch wenn es nicht
> Teil deiner eigentlichen Aufgabe ist. Jeder hardcoded value ist technische Schuld.

---

## 🎯 Core Principles (SOTA 2026)

### 1. DRY - Single Source of Truth

* ***Configuration:** All cluster config in `deploy/k3s/config-global.yaml`
* ***Images:** Centralized version management, no hardcoded tags
* ***Labels:** Standard Kubernetes labels + Fluxibri custom labels
* ***Resources:** Tiered resource templates (minimal/small/medium/large/gpu)
* ***Deployments:** Base templates + Kustomize overlays, not duplicate YAMLs
* ***Registry:** Reference `config-global.yaml`, never hardcode `registry.registry.svc.cluster.local:5000`

**DRY enforcement (agents & reviewers):**

* Agents **must** prefer references over copies and point to the single source of truth (SST) when available. If a PR introduces duplication, the PR must either extract the SST or include a short justification plus a TODO to consolidate (maintainers will not accept long-term duplication).
* CI enforcements: `check-no-hardcoded-registries.yml` (registry/IPs) and `check-doc-duplicates` (heuristic) will flag common DRY violations; reviewers must verify SST updates for non-trivial changes.
* Agent behaviour: when asked to create or modify code/docs, agents should search for existing canonical location(s) and update them instead of creating copies; if none exists, agents should create an SST and add a doc note pointing to it.

### 2. KISS - Simplicity First

* ***Makefile:** Single entry point for all operations (`deploy/k3s/Makefile`)
* ***Kustomize:** Use overlays, not duplicated YAMLs
* ***Scripts:** Consolidated, not scattered (180 YAML files → use Kustomize)
* ***Documentation:** Follow Diátaxis (Tutorials/How-to/Reference/Explanation)
* ***Avoid Duplication:** Archive experimental variants, use single canonical deployment

### 3. SOTA - Modern Best Practices

* ***GitOps:** Declarative, version-controlled infrastructure
* ***Observability:** Prometheus + Grafana + Kepler (energy-aware)
* ***Multi-Arch:** Native ARM64 + AMD64 builds (no emulation)
* ***Zero-Trust:** Network policies, RBAC, pod security standards
* ***Adaptive Steering:** Energy-aware resource quotas (see [RESOURCE_MANAGEMENT.md](docs/4_explanation/architecture/RESOURCE_MANAGEMENT.md)) and scale-to-zero (KEDA)

### 4. Anti-Patterns to Avoid (DRY Violations)

**❌ DON'T:**

* Create 3 separate deployment files for CPU/GPU/Jetson variants
* Hardcode registry URLs in deployment manifests
* Duplicate RBAC, ConfigMaps, Services across similar deployments
* Keep experimental deployments in production directories
* Duplicate documentation across multiple files
* ***Modify upstream deployment files directly** (will be overwritten)

**✅ DO:**

* Use Kustomize base + overlays for deployment variants
* Reference `images` in kustomization.yaml, not hardcoded in YAML
* Extract common patterns into base templates
* Archive experiments to `archive/` directory
* Consolidate docs, maintain single source per topic
* ***Use Kustomize patches for external integrations** (non-invasive)

### Issue Tracking & Iteration Workflow

**Issue Types:**
- `BLOCKER`: Critical issue blocking progress
- `FEATURE`: New capability request
- `CLEANUP`: Technical debt / legacy removal

**Iteration Structure:**
```
Iteration Issue
├── Sprint 1: Immediate (This Week)
├── Sprint 2: Short-term (Next Week)
└── Sprint 3: Medium-term (This Month)
```

**Key Issues (2026-03):**
- #3356: Eco tier RAM insufficient (Workaround: tiny-v1)
- #3357: Cognee requires tool-calling (Workaround: heavy warm)
- #3358: Need 32GB+ node for 3B+ models
- #3361: End-user UX documentation

### 5. 🚨 CRITICAL: Eliminate Hardcoded Values

* **Hardcoded values are FORBIDDEN and must be ACTIVELY ELIMINATED.**

> **Pflicht für alle (Menschen & KI-Agents):**
> Wenn du beim Arbeiten hardcoded values findest - ersetze sie sofort durch Konfiguration,
> auch wenn es nicht Teil deiner Aufgabe ist. Dies ist keine optionale Verbesserung,
> sondern eine Kernpflicht. Hardcoded values sind technische Schuld, die das Projekt beschädigt.

They create maintenance nightmares, break portability, and violate DRY.

* **❌ NEVER hardcode:**
```yaml
# BAD - hardcoded registry URL
image: registry.registry.svc.cluster.local:5000/llama-box:latest

# BAD - hardcoded IP addresses
host: <NFS_SERVER_IP>

# BAD - hardcoded ports
nodePort: 30500

# BAD - hardcoded usernames
user: <user>@<node-ip>
```

* **✅ ALWAYS use configuration:**
```yaml
# GOOD - reference config-global.yaml
image: ${REGISTRY_URL}/llama-box:${LLAMA_VERSION}

# GOOD - use Kustomize images transformer
images:
 - name: llama-box
newName: registry.registry.svc.cluster.local:5000/llama-box

# GOOD - use variables/ConfigMaps
env:
 - name: REGISTRY_URL
valueFrom:
configMapKeyRef:
name: cluster-config
key: registry.url
```

* **Where configuration lives:**
| Value Type | Source |
|------------|--------|
| Registry URL | `deploy/k3s/config-global.yaml` → `registry.url` |
| Image Tags | `kustomization.yaml` → `images:` |
| Node IPs | `deploy/k3s/CLUSTER_STATE.md` (reference, never hardcode) |
| SSH Users | `~/.ssh/config` or scripts with variables |
| Ports | Service definitions, never hardcoded in apps |

* **Why this matters:**
 - Cluster IPs may change (DHCP, new hardware)
 - Registry ports may change (NodePort allocation)
 - Usernames differ per node (cpu-worker vs jetson-user)
 - Hardcoded values break when copied to new clusters

### 6. External Integration Pattern (SOTA 2026)

When integrating external projects (e.g., customer apps):

* **Pattern: Non-Invasive Kustomize Patches**
```yaml
# kustomization.yaml
images:
 - name: upstream-registry.com/app  # Match upstream
newName: registry.registry.svc.cluster.local:5000/app   # Override to cluster standard

patchesStrategicMerge:
 - patches/fix-config.yaml           # Override incorrect values
```

* **Benefits:**
 - ✅ Upstream files remain unmodified
 - ✅ External team can update freely
 - ✅ Cluster-specific fixes applied at deploy time
 - ✅ No merge conflicts on updates

* **See:** `customer-projects/` for reference implementation

### 7. Open WebUI Hybrid Customization Pattern (SOTA 2026)

When customizing the Open WebUI interface, we strictly separate global UI elements from chat-specific logic to avoid breaking its heavily isolated Svelte DOM.

* **Pattern A: Global UI (Static Mounts)**
  - **Use Case:** Welcome modals, background trackers (ingestion polling), global CSS overrides, branding.
  - **Implementation:** Mount custom JavaScript and CSS as read-only volumes directly over Open WebUI's auto-loaded dummy files.
  - **Path:** Mount to `/app/backend/open_webui/static/loader.js` and `/app/backend/open_webui/static/custom.css`.
  - **Why:** 100% update-safe, survives container recreation, does not require patching the internal SQLite DB (which was removed in v0.8.x), and requires no custom Docker image build (DRY/KISS).

* **Pattern B: Chat Logic (Native Functions & Tools)**
  - **Use Case:** Custom action buttons inside the chat, interactive charts, specific LLM behaviors.
  - **Implementation:** Use Open WebUI's native Python "Functions" (Pipes/Filters) or "Tools". The LLM responds with Markdown that Open WebUI natively renders.
  - **Why:** Modifying the chat DOM via external JavaScript (`MutationObserver`) is an anti-pattern that breaks easily due to Svelte's reactivity.

* **❌ DON'T:**
  - Create Python scripts that attempt to `UPDATE config SET data = ...` in the internal `webui.db` (Legacy approach).
  - Use `MutationObserver` in `loader.js` to deeply hook into the inner chat window elements.

### SOTA 2026 Integration (Cognee/Docling/Open WebUI)

Fluxibri uses a robust "Shadow Asset Pattern" to ensure custom UI stability and a tiered ingestion strategy.

* **UI Persistence**: Custom JavaScript (`loader.js`) and CSS (`custom.css`) are protected via read-only shadow mounts in `deploy/compose/assets/ux/`.
* **Direct Ingestion**: Developers can use `scripts/fluxibri-ingest.py` to process documents without the WebUI.
* **Visibility**: Real-time feedback is provided via the `ingest-status-api` (Port 8090).

 ---

## 📋 Before Every Change (Mandatory)

```bash
# 1. Validate YAML syntax
make validate

# 2. Dry-run deployment
make diff

# 3. Run pre-commit checks
make precommit

# 4. Update CHANGELOG.md under [Unreleased]
vi CHANGELOG.md

# 5. Update relevant docs
vi docs/...
```

> Note: For status reports and operational snapshots, follow the Status policy. Agents and bots should check `docs/3_reference/LLM_Performance_Tuning.md` for current baselines, and archive obsolete status snapshots to `docs/7_archive/status/`.

 ---

## 🏗️ Architecture (Current State - March 2026)

### Cluster Topology (DRY - Single Definition)

* **Configuration File:** `deploy/k3s/config-global.yaml`

* **Currently Deployed Services (March 2026):**
```
Core Infrastructure:
Registry        → registry.registry.svc.cluster.local:5000
CoreDNS         → Cluster DNS
Traefik         → Ingress controller (K3s built-in)
metrics-server  → Resource metrics
local-path-prov → Dynamic PV provisioning

LLM Inference (llama.cpp Stack - Model Tier Selection):
llama-box-eco         → 0.5B CPU inference (Qwen2.5-0.5B, ConfigMap-driven)
llama-box-performance → 2B-VL Vision GPU (Qwen2-VL-2B, KEDA scale-to-zero)
llama-box-distributed → 30B-A3B RPC Coordinator (Qwen3-30B-A3B, minReplicaCount=1)
litellm               → Unified proxy + MCP injection (llama-box-system)

Model Selection: Single source of truth in `model-tier-selection` ConfigMap
  → See `docs/2_how-to/guides/Model_Tier_Selection.md` for details
  → See `docs/2_how-to/use/Enduser_Knowledge_Ingest_Guide.md` for user guide

AI Stack:
Open WebUI v0.8.10    → Primary chat UI (default ns, 2 replicas)
OpenManus Agent       → Task/planning agent (default ns)
Cognee MCP            → GraphRAG memory backend (default ns)
cognee-mcp-user-proxy → Multi-user SSE proxy for Cognee (default ns)
Embedding Server      → Local sentence-transformer embeddings (default ns)
Ingest Status API     → Real-time ingestion feedback (port 8090)
Ingest Watcher        → Docling-powered ingestion pipeline (default ns)
Docling               → Layout-aware document parsing service (default ns)

MCP Servers (stdio via kubectl exec):
mcp-filesystem  → 2 replicas
mcp-fetch       → 3 replicas
mcp-searxng         → 2 replicas (default ns)
mcp-knowledge-monitor → 1 replica (default ns)
mcp-sqlite          → 1 replica
mcp-router      → 2 replicas
mcp-git         → 2 replicas

Observability:
Prometheus      → kube-prometheus-stack (monitoring namespace)
Grafana         → Dashboards + Alerting (monitoring namespace)
Kepler          → Energy monitoring DaemonSet (kepler-system)

Support Services:
SearXNG         → Privacy-preserving web search (search namespace)
n8n             → Workflow automation (llama-box-system namespace)
Host Baseline   → DaemonSet resource monitoring (all nodes)

Customer Projects:
pxltshirt       → Customer deployment (pxltshirt namespace)
```

* **Planned / Future:**
 - ⏳ Tekton → CI/CD pipelines
 - ⏳ Netbird → Mesh networking

* **Previously Removed/Archived:**
 - ❌ EXO (MLX-only/Apple Silicon — incompatible hardware)
 - ❌ KubeAI (replaced by llama.cpp)
 - ❌ Ollama (replaced by llama.cpp)
 - ❌ MCP Gateway (replaced by direct stdio transport)
 - ❌ Redis Worker Queues (replaced by LiteLLM/KEDA)
 - ❌ Custom Go Cascade Routing (replaced by LiteLLM)
 - ❌ comfyui (removed 2026-03-11, 0 replicas)
 - ❌ mcp-open-brain (replaced by cognee-mcp-user-proxy)

 ---

```yaml
# See config-global.yaml for full details
7 Nodes Total (codeai node retired 2026-03-09):
 - 1 Control Plane (RPi5, ARM64 - raspillm8850)
 - 6 Workers:
   - 2 GPU Nodes (AMD ROCm @ fluxibriserver, NVIDIA Jetson @ codeaijetson-desktop)
   - 1 Qualcomm Adreno (thinkpad-t14s-gen-6)
   - 3 CPU/Eco Nodes (pi-worker-1, codeai-esprimo-q958, codeai-worker-amd64)
# Live IPs/status: see deploy/k3s/CLUSTER_STATE.md (never hardcode IPs!)
```

* **Currently Deployed Services (January 2026):**
```
Core Infrastructure:
Registry        → registry.registry.svc.cluster.local:5000 (artifacts, HTTP)
CoreDNS         → Cluster DNS
metrics-server  → Resource metrics
local-path-prov → Dynamic PV provisioning

LLM Inference (llama.cpp Stack):
llama-box-server → OpenAI-compatible API (llama-box-system namespace)
llama-box-worker → RPC Worker DaemonSet auf GPU-Nodes (AMD ROCm, NVIDIA CUDA)
Multi-arch Images → amd64 + arm64 via Docker Buildx Bake

AI Agent Integration:
MCP Servers     → 7 servers (filesystem, fetch, git, searxng, sqlite, router)
Energy Steering → Real-time cluster control loop integrated using Kepler metrics

Observability:
Prometheus      → kube-prometheus-stack (monitoring namespace)
Grafana         → Dashboards + Alerting (monitoring namespace)
Kepler          → Energy monitoring DaemonSet (kepler-system, 3 AMD64 nodes)

Support Services:
SearXNG         → Privacy-preserving web search (search namespace)
Host Baseline   → DaemonSet (resource monitoring on all 7 nodes)

Customer Projects:
pxltshirt       → Customer deployment (pxltshirt namespace)
```

* **Planned but Not Yet Deployed:**

 - ⏳ Traefik → Using K3s default ingress currently
 - ⏳ Tekton → CI/CD pipelines (future)
 - ⏳ Netbird → Mesh networking (future)

* **Previously Removed/Archived:**
 - ❌ EXO (archived - v0.3.0+ is MLX-only/Apple Silicon, not compatible with our hardware)
 - ❌ KubeAI (experimental, replaced by llama.cpp)
 - ❌ Ollama (replaced by llama.cpp)
 - ❌ MCP Gateway (replaced by direct stdio transport)
 - ❌ MCP Puppeteer (disabled - needs stdin keepalive fix)
 - ❌ Redis-based Worker Queues (deprecated in favor of LiteLLM/KEDA)
 - ❌ Custom Go Cascade Routing (replaced by LiteLLM priority routing)
 - ❌ Node Registry for Inference (replaced by LiteLLM/llama-box discovery)
 - ❌ Redundant Docs (archived `docs/3_reference/features.md`, deleted `docs/DEPLOY.md` in Jan 2026)

 ---

## 📊 Operational Baseline (March 2026)

 - **Cluster footprint:** ~100 pods across 13 namespaces
 - **Nodes:** 7 nodes, all Ready (1 control-plane + 6 workers; `codeai` retired 2026-03-09)
 - **Workstation differentiation:** `codeai-thinkpad-t14s-gen-6` (re-joined 2026-03-13) and `codeai-worker-amd64` tagged `fluxibri.ai/workstation=true`; infra workloads prefer `codeai-fluxibriserver` and `codeai-esprimo-q958`
 - **Namespaces:** default, kube-system, registry, search, pxltshirt, monitoring, kepler-system, kepler, llama-box-system, montage-ai, twingate, cert-manager, kube-public, kube-node-lease (active)
 - **Storage:** local-path provisioner + NFS client; Cognee PVC on `codeai-fluxibriserver`
 - **AI Stack:** Open WebUI v0.8.10 ✅ | Cognee GraphRAG ✅ | OpenManus ✅
 - **AI Stack Health Command:** `make -C deploy/k3s ai-health` → calls `scripts/ops/check-ai-stack-health.sh`
 - **Known non-functional:** `twingate-connector` (scaled to 0, missing token)
## 🛑 Blocker Audit & Status (March 2026)

### 1. Registry DNS Flakiness
- **Symptom**: `ErrImagePull` on specific nodes (e.g., `codeai-fluxibriserver`).
- **Root Cause**: Intermittent CoreDNS failures on RPi5 control plane or node-local DNS issues.
- **Workaround**: Use ClusterIP `10.43.173.243` or NodePort `192.168.1.12:30500` in manifests.

### 2. KEDA Cold Start Latency (Resolved 2026-03-12)
- **Status**: ✅ **RESOLVED**
- **Symptom**: 500/Timeout errors when first selecting `perf` or `distributed` models.
- **Root Cause**: Deployment is scaled to zero; backend initialization takes ~15-30s.
- **Fix**: Standardized LiteLLM timeouts to 60s for GPU tiers.

### 3. Open WebUI Ollama Loop (Resolved 2026-03-11)
- **Status**: ✅ **RESOLVED**
- **Symptom**: 500/506 errors on `/ollama/api/version`.
- **Fix**: Force `ENABLE_OLLAMA_API="false"` in deployment.

### 4. External Connectivity (Resolved 2026-03-12)
- **Status**: ✅ **RESOLVED**
- **Symptom**: `cognee.fluxibri.lan` connection refused or 500 errors.
- **Root Causes**:
  1. DNS mismatch (resolving to retired node or NFS server).
  2. NetworkPolicy blocking Traefik Ingress traffic.
  3. Cognee visualizer hardcoded relative paths and directory conflicts.
- **Fixes**:
  - Pointed `cognee.fluxibri.lan` to `.12` in workstation `/etc/hosts`.
  - Applied `cognee-graph-visualizer-allow` NetworkPolicy.
  - Patched `app.py` via ConfigMap to use absolute paths and handle parent directories correctly.
- **Verification**: `curl` to `https://cognee.fluxibri.lan/graphs/anonymous` returns 200 OK.

### 5. Namespace Metadata Consistency (Resolved 2026-03-16)
- **Status**: ✅ **RESOLVED**
- **Symptom**: NetworkPolicies fail to allow Traefik/Ingress traffic.
- **Root Cause**: `kube-system` missing `name: kube-system` label.
- **Fix**: Use `kubernetes.io/metadata.name: kube-system` in all selective NetPols.

### 6. Duplicate Ingress for cognee.fluxibri.lan (Resolved 2026-03-16)
- **Status**: ✅ **RESOLVED**
- **Symptom**: 500 errors when accessing `cognee.fluxibri.lan`.
- **Root Cause**: `cognee.fluxibri.lan` defined in both `open-webui/ingress.yaml` and `cognee/resources/ingress-ui.yaml`.
- **Fix**: Removed duplicate rule from `open-webui/ingress.yaml`, kept dedicated `cognee/resources/ingress-ui.yaml`.


### 6. mcp-git Pods Missing — Quota Violation (Resolved 2026-03-13)
- **Status**: ✅ **RESOLVED**
- **Symptom**: `mcp-git` deployment had 2 replicas but 0 pods; `FailedCreate: must specify requests.cpu for: setup-git`
- **Root Cause**: `setup-git` init container had no `resources.requests` — violated `default-quota` ResourceQuota.
- **Fix**: Added `requests: cpu: 10m, memory: 32Mi` + `limits: cpu: 100m, memory: 64Mi` to `setup-git` initContainer in `mcp-git-deployment.yaml`.
- **Follow-up fix**: Switched the main container to the same keepalive stdio pattern used by the other MCP pods (`sleep infinity`) and replaced the live placeholder secret with a valid local ed25519 key plus `known_hosts`, restoring successful MCP `initialize` handshakes via `kubectl exec`.

### 7. mcp-sqlite Stuck ContainerCreating — Orphaned PVC (Resolved 2026-03-13)
- **Status**: ✅ **RESOLVED**
- **Symptom**: `mcp-sqlite` stuck `ContainerCreating` for 102+ minutes; `FailedMount: path does not exist`
- **Root Cause**: `codeai-thinkpad-t14s-gen-6` re-joined cluster (AGE: 98m); local-path storage directory was cleared on the node.
- **Fix**: Force-deleted pod + patched finalizer off PVC → deleted PVC + re-applied kustomize → fresh PVC `Bound` on new local-path volume.

### 8. embedding-server Rolling Update Stuck (Resolved 2026-03-13)
- **Status**: ✅ **RESOLVED**
- **Symptom**: New pod pending 13h+ (`Insufficient cpu`). `codeai-fluxibriserver` at 95% CPU requests (7635m/8000m). `maxSurge=1, maxUnavailable=0` couldn't create new pod before deleting old.
- **Fix**: Changed `strategy.type: Recreate` in `embedding-server.yaml` (appropriate for single-replica, single-node deployments), added missing template labels, deleted old pod to trigger Recreate cycle.

### 9. Twingate CrashLoopBackOff ~867 Restarts (Resolved 2026-03-13)
- **Status**: ✅ **RESOLVED (runtime recovered)**
- **Symptom**: `twingate-connector` pods crashing continuously for 2+ days (`none of ["TWINGATE_ACCESS_TOKEN", "ACCESS_TOKEN"] are set`).
- **Root Cause**: Deployment created without setting the required auth token secret.
- **Action**: Initially scaled to 0 to stop log pollution and wasted scheduler cycles.
- **Current State (2026-03-13)**: Deployment observed back at `1/1 Running` with `0` restarts in live checks.

### 10. model-storage-init Quota Failures + worker-amd64 Disk GC Pressure (Updated 2026-03-13)
- **Status**: 🟡 **PARTIALLY RESOLVED**
- **Symptom A**: `job/model-storage-init` repeatedly emitted `FailedCreate` due to `llama-box-quota` (`must specify requests.cpu` / `requests.memory` for container `setup`).
- **Fix A**: Added `resources.requests` (`cpu: 10m`, `memory: 32Mi`) and `resources.limits` (`cpu: 100m`, `memory: 128Mi`) to `deploy/k3s/apps/shared-storage/model-storage-setup.yaml`; recreated job and verified `Completed`.
- **Symptom B**: `node/codeai-worker-amd64` still emits `FreeDiskSpaceFailed` (image GC could not free requested bytes) despite `DiskPressure=False`.
- **Fix B (in progress)**: Rolled out dynamic kubelet storage hardening on `codeai-worker-amd64` via `scripts/ops/harden-nodes.sh` (new config file `/etc/rancher/k3s/config.yaml.d/30-fluxibri-storage-gc.yaml`) with percentage-based eviction and image-GC thresholds (`nodefs/imagefs 8%`, `image-gc-high=80`, `image-gc-low=65`) plus reclaim floor.
- **Access blockers resolved**: `codeai-esprimo-q958` (SSH key mismatch) and `codeai-thinkpad-t14s-gen-6` (SSH daemon missing) were recovered via `kubectl debug` host-level repair; both nodes are now reachable via key-based SSH and have storage-GC config present.
- **Aggressive cleanup executed (2026-03-13)**: Removed obsolete `/var/lib/exo-models` on hot nodes, removed stale `/var/lib/ollama` and `/var/lib/buildkit` on `pi-worker-1`, and aggressively pruned non-production Docker Buildx containers/volumes on `codeai-worker-amd64`.
- **Current Analysis**: Nodes remain `Ready` and `DiskPressure=False`; `codeai-worker-amd64` root FS reduced from ~88% to ~75% used (55Gi → 112Gi free). `pi-worker-1` reduced from ~65% to ~52% used (40Gi → 54Gi free), and stale Buildx containers + state volumes were fully removed.
- **High-ROI cleanup applied**: Removed stale model duplicate `qwen2.5-3b-instruct-q4_k_m.gguf.tmp` (~1.9GiB) from `/var/lib/llama-box-models/llama-box` on `codeai-worker-amd64`; model cache footprint dropped from ~22Gi to ~20Gi while keeping the canonical `.gguf` artifact intact.
- **ROCm scheduling mismatch resolved**: `llama-box-worker-rocm` requested `hugepages-2Mi: 1Gi` while the target node only advertised `512Mi`. Updated worker manifest to `512Mi` and re-applied via kustomize; DaemonSet recovered to `DESIRED=1, READY=1`.
- **SearXNG scrape-noise reduced**: Disabled pod/service Prometheus scrape annotations for `search/searxng` because `/stats` produced HTML and generated repeated unsupported content-type errors in Prometheus.
- **Prometheus stale-target cache resolved**: Even after annotation fixes, Prometheus still retained down `kubernetes-pods` targets for removed SearXNG pod IPs (`10.42.2.180`, `10.42.2.185`) scraping `/stats`; a targeted `deployment/prometheus` restart cleared stale discovery cache and removed those residual targets from `/api/v1/targets`.
- **node-exporter probe hardening applied (runtime)**: The hotspot pod on `codeai-worker-amd64` showed intermittent readiness timeouts with chart-default probe settings (`timeoutSeconds: 1`). Applied a low-risk DaemonSet patch to `timeoutSeconds: 3`, `periodSeconds: 15`, `failureThreshold: 5` for liveness/readiness; DaemonSet rolled out `7/7` and warning stream showed no fresh node-exporter probe failures immediately after rollout.
- **Active volume validation**: The remaining anonymous Docker volume on `codeai-worker-amd64` is intentionally retained because it is mounted by `local-registry` at `/var/lib/registry`.
- **Rollout Completion**: Dynamic storage hardening is now present on all 7 nodes (workers + control-plane `raspillm8850`).
- **Status (2026-03-15)**: ✅ **RESOLVED** — Disk pressure resolved; all nodes `Ready`, `DiskPressure=False`.

### 11. Ingest Pipeline: Cognify Tool-Call Schema Incompatibility (Ongoing)
- **Status**: 🟡 **KNOWN BEHAVIOR — mitigation in place**
- **Symptom**: `cognee_cognify_inflight` stalls for 300–600s under model fallback pressure (`heavy → perf/eco`). Error: `Instructor does not support multiple tool calls, use List[Model] instead`.
- **Root Cause**: Small local models (`perf`, `eco` tiers) respond with plain text instead of `tool_calls` JSON — breaks Cognee/Instructor contract.
- **Mitigation**: `LLM_INSTRUCTOR_MODE=""` (auto-detect) + dedicated failure codes `instructor_tool_call_incompatible` / `llm_router_no_available_deployment` in watcher.
- **Pending resolution**: Pin Cognee ingest path to `heavy` tier only; disable fallback to non-tool-call-capable tiers for ingest.
- **Operational guidance**: See `docs/2_how-to/deploy/Ingest_Pipeline_Monitoring.md` → "Current Operational Status".

### 12. Ingest Pipeline Scale-to-Zero Autoscale (Resolved 2026-03-15)
- **Status**: ✅ **RESOLVED**
- **Summary**: `docling` and `embedding-server` idle at `replicas: 0`; watcher-driven scale on demand.
- **NetworkPolicy note**: K8s API ClusterIP `10.43.0.1:443` is DNAT'd to control-plane `:6443`; `allow-external-https` (port 443) does not cover this. Added explicit `allow-ingest-watcher-k8s-api` NetworkPolicy for port 6443.
- **Validated**: `dependency.scale.requested` + `dependency.scale.ready` events confirmed in watcher logs; `docling` ready in ~15s after scale-up request.

### 13. Eco Tier RAM Insufficient for Tool-Calling Models (Ongoing)
- **Status**: 🔴 **ONGOING - Workaround Applied**
- **Symptom**: OOM when running Qwen2.5-7B (4.5GB) or Qwen2.5-3B (~2GB) on eco tier
- **Root Cause**: Nodes have only 16GB RAM, models need 4-8GB + KV-cache overhead
- **Current Workaround**: Using tiny-v1 (0.5B model) which works reliably
- **Structural Solution Needed**: Add 32GB+ RAM node OR use aggressive Q2/Q3 quantization
- **GitHub Issue**: #3356

### 14. Cognee Ingest Requires Tool-Calling (Ongoing)
### 14. Cognee Ingest Requires Tool-Calling (Ongoing)
- **Status**: 🔴 **ONGOING — SGLang blocked, pivot to vLLM ROCm**
- **Symptom**: Cognify fails with "Instructor does not support multiple tool calls"
- **Root Cause**: llama.cpp does NOT produce structured `tool_calls` JSON (Instructor library requirement)
- **Testing (2026-03-16)**: Even Qwen2.5-7B-Q4 on heavy tier (warm) fails with same error. Confirmed architectural, not cold-start.
- **Current Workaround**: minReplicaCount=1 for heavy tier; cognify still fails regardless.
- **SGLang Blocker (confirmed 2026-03-16)**: All `lmsysorg/sglang` ROCm images target MI300X/MI350X (gfx942/gfx950). Cluster GPU is RX 7900 XTX (gfx1100, RDNA3). Tag `v0.4.1-rocm` does not exist. No gfx1100-compatible prebuilt SGLang image found (500 tags scanned). `sglang-server` scaled to replicas: 0.
- **Pivot**: vLLM ROCm `rocm/vllm:rocm7.0.0_vllm_0.11.2_20251210` (generic ROCm 7.0 build, includes gfx1100 AMDGPU targets). Needs GPU detection test on fluxibriserver.
- **Structural Solution**:
  1. Test `rocm/vllm:rocm7.0.0_vllm_0.11.2_20251210` on fluxibriserver (GPU detection)
  2. Mirror to local registry → create `vllm-server.yaml` manifest
  3. Route cognify path to vLLM-only runtime (no perf/eco fallback)
  4. Keep external API (Anthropic/OpenAI) as emergency fallback only
- **Decision doc**: `docs/2_how-to/deploy/SGLang_Tool_Calling_Decision_2026-03-16.md`
- **GitHub Issue**: #3357

---

## Structural vs Workaround Analysis (2026-03-16)

| Blocker | Workaround | Structural Solution | Status |
|---------|------------|---------------------|--------|
| Eco RAM | tiny-v1 (0.5B) | Add 32GB node | ✅ Working |
| Tool-Calling (#3357) | minReplicaCount=1 | SGLang blocked (gfx1100 ≠ mi30x/mi35x); pivot to vLLM ROCm rocm7.0 | 🟡 In progress |
| Qwen3 bugs | Use Qwen2.5 | Avoid Qwen3 with llama.cpp | ✅ Known |
| HF URLs | Manual updates | Local model registry | 📋 Pending |

### Key Finding (2026-03-16)

**llama.cpp does NOT support tool-calling reliably.** Even Qwen2.5-7B-Q4 fails with:
```
Instructor does not support multiple tool calls, use List[Model] instead
```

This is a fundamental limitation of llama.cpp's autoparser. The only solutions are:
1. Deploy vLLM or SGLang (proper tool-calling)
2. Use external APIs (Anthropic/OpenAI) for cognify
3. Accept degraded mode (embedding-only, no graph)

### Tool-Calling Research (2026-03-16)

**Benchmark Results (BFCL v4):**
- Qwen3-14B: 0.971 F1 (best open model, needs vLLM/SGLang)
- Qwen3-8B: 0.919 F1 (same)
- Qwen2.5-7B-Q4: 0.753 F1 (works with llama.cpp) ← CURRENT
- Qwen2.5-7B-Q2: ~0.5 F1 (too aggressive)

**llama.cpp Compatibility Issues:**
- Qwen3 has known bugs with llama.cpp autoparser
- Tool-calling fails with "Instructor does not support multiple tool calls"
- Solution: Use vLLM or SGLang instead of llama.cpp

**Recommended Path Forward:**
1. Complete SGLang local-registry image path and validate tool-calling with Qwen3-8B
2. Route ingest `cognify` to SGLang-only path in LiteLLM (disable perf/eco fallback)
3. Keep llama.cpp for eco/perf tiers (non-tool-calling)
4. Current state: Qwen2.5-7B-Q4 GGUF remains active heavy fallback until SGLang passes acceptance tests

**Goal**: Move from reactive workarounds to proactive architecture.
---
**Current Build Status**: v1.5.5 Stable | Ingress Healthy ✅ | Cognee Online ✅
 operational; SSE path injected via LiteLLM
 - **Inference:** Multi-tier llama.cpp fleet stable; eco active, perf/distributed KEDA scale-to-zero
 - **Search:** SearXNG in `search` ns, mcp-searxng in `default` ns — both active
 - **Observability:** Prometheus + Grafana + Kepler operational
 - **DRY/KISS:** Single-source config in `deploy/k3s/config-global.yaml`

* **llama.cpp Inference Fleet (January 2026):**

 - **Status:** ✅ **ACTIVE** - Multi-tier model serving architecture implemented
 - **Architecture:**
 - `llama-box-server-eco` (Deployment) - 0.5B CPU logic (Low Power)
 - `llama-box-server-performance` (Deployment) - 2B-VL Vision model (GPU Speed)
 - `llama-box-server-distributed` (Deployment) - 32B RPC Coordinator (High Reasoning)
 - `llama-box-worker` (DaemonSet) - RPC Workers for the Distributed tier
 - **Available Manifests:** `deploy/k3s/llama-box/`
 - `server-eco.yaml` - Eco tier
 - `server-performance.yaml` - Performance tier
 - `server-distributed.yaml` - Distributed tier
 - `services.yaml` - Tiered ClusterIP and NodePort Services (`llama-box-api-eco`, `-performance`, `-distributed`)
 - `ingress.yaml` - Traefik Ingress routing
 - **Service Endpoints:**
 - Eco: `llama-box-api-eco.llama-box-system.svc.cluster.local:8080`
 - Performance: `llama-box-api-performance.llama-box-system.svc.cluster.local:8080`
 - Distributed: `llama-box-api-distributed.llama-box-system.svc.cluster.local:8080`
 - **Known Limitations:**
 - ARM64 bug in llama.cpp (Issue #13891) - temporarily nodeSelector set to amd64 for the worker/distributed tiers.

 ---

## 🤖 AI Agent Integration (SOTA 2026)

> New developers using agents: start with the Developer Quickstart (3–5 minutes) at `DEVELOPER_QUICKSTART.md` and then follow `AGENTS.md` for agent-specific setup and MCP server configuration.

### MCP Servers - Official Anthropic Open Source (Updated 2026-01-27)

*Architecture: Dual Routing Path Strategy (SOTA 2026)*

Fluxibri employs two distinct paths for Model Context Protocol (MCP) integration to balance persistence and performance.

1.  **Server-Side Injection (SSE Path)**:
    - **Core Server**: **LiteLLM** (Port 4000) acts as a centralized MCP client.
    - **Transport**: HTTP Server-Sent Events (SSE).
    - **Behavior**: LiteLLM maintains persistent connections to servers like `cognee-mcp-user-proxy`. It injects these graph-based memory tools into *every* model automatically.
    - **Primary Goal**: Sovereign "Eternal Memory", cross-agent knowledge graphs, dataset-level multi-tenant isolation.
    - **Routing**: `Enduser -> Open WebUI -> LiteLLM -> cognee-mcp-user-proxy (SSE)`.

2.  **Direct Client Binding (stdio Path)**:
    - **Core Client**: High-performance agents (e.g., `claude-code`, VS Code Cline).
    - **Transport**: stdio (JSON-RPC over Pipes via `kubectl exec`).
    - **Behavior**: The agent connects directly to the MCP pod. This bypassing the proxy for data-intensive operations (full filesystem reads, local git).
    - **Primary Goal**: Maximum throughput, local isolation, and interactive tool usage.
    - **Routing**: `Agent -> kubectl exec -> mcp-pod (stdio)`.

*Deployment Status (2026-03-11 - OPERATIONAL):*
 - ✅ **cognee-mcp** (1/1 pod): GraphRAG backend. Image: `cognee/cognee-mcp:main`.
 - ✅ **cognee-mcp-user-proxy** (1/1 pod): SSE proxy with user impersonation + hybrid search. ConfigMap-backed (python:3.11-slim).
 - ✅ **mcp-filesystem** (2/2 pods): stdio.
 - ✅ **mcp-fetch** (3/3 pods): stdio.
 - ✅ **mcp-searxng** (2/2 pods): stdio.
 - ✅ **mcp-sqlite** (1/1 pod): stdio.
 - ✅ **mcp-router** (2/2 pods): stdio.
 - ✅ **mcp-git** (2/2 pods): stdio. Official Anthropic implementation.
 - Registry: TLS-enabled with CA-signed certificates.

* **Why stdio instead of HTTP:**
 - ✅ MCP protocol is **designed for stdio** (JSON-RPC over pipes)
 - ✅ Native transport - no HTTP translation layer needed
 - ✅ Simple, fast, reliable - leverages existing kubectl
 - ✅ Kubernetes-native - no custom gateway maintenance
 - ❌ HTTP wrappers add complexity, latency, protocol mismatch

### 🛠️ Service Registry (SOTA 2026)

| Service | Environment | Access Path | Description |
| :--- | :--- | :--- | :--- |
 | **Open WebUI v0.8.10** | default | `http://open-webui.default.svc:8080` | `openwebui.fluxibri.lan` |
 | **Cognee Graph Visualizer** | default | `http://cognee-graph-visualizer.default.svc:8001` | `cognee.fluxibri.lan` |
| **LiteLLM** | Cluster | `litellm.llama-box-system:4000` | Unified AI Model Proxy |
| **Cognee** | Cluster | `cognee-mcp.default:8000` | GraphRAG Memory Backend |
| **SearXNG** | Cluster | `searxng.search:8080` | Private Search Engine |
| **Ingest API** | Cluster | `ingest-status-api.default:8090` | Document Ingestion Bus |

### 🤖 Supported AI Agents

| Agent | Transport | Configuration | Reliability |
| :--- | :--- | :--- | :--- |
| **Claude CLI** | `stdio` | `claude-local` alias | High |
| **Cline (VSCode)** | `stdio` | `mcpServers` (Config) | High |
| **GitHub Copilot** | `sse` / `stdio` | `settings.json` (MCP) | Medium |
| **OpenManus** | `sse` | Native Injection | Experimental |

### 🧭 Local Inference Aliases

| Alias | Target | Use Case |
| :--- | :--- | :--- |
| `claude` | `api.anthropic.com` | Production / High Reasoning |
| `claude-local` | `fluxibri:4000/v1` | Offline / Private Development |
| `llm-eco` | `llama-box-eco:8080` | Low-power / Logic checks |

### 📦 MCP Server Fleet

| Server | Role | Transport | Replicas |
| :--- | :--- | :--- | :--- |
| **mcp-filesystem** | file i/o | `stdio` | 2 |
| **mcp-searxng** | search | `stdio` | 2 |
| **mcp-fetch** | fetch | `stdio` | 3 |
| **mcp-sqlite** | database | `stdio` | 1 |
| **mcp-router** | routing | `stdio` | 2 |
| **mcp-knowledge-monitor** | ingestion tracking | `sse` | 1 |
| **cognee-mcp** | memory | `sse` | 1 |

### 🚀 Environment Setup Automation (SOTA 2026)

Open WebUI setup is standardized through a REST-driven automation approach to ensure consistent environment state across cluster deployments.

* **Pattern: REST-Driven Configuration**
  - **Goal**: Zero manual setup in the Admin panel.
  - **Tool**: `scripts/ops/automate-open-webui-setup.py`
  - **Mechanism**: Bootstraps an Admin JWT using the cluster's `WEBUI_SECRET_KEY` and configures connections (LiteLLM), models, and UI branding via `/api/v1/configs/*` endpoints.

* **Canonical API Endpoints (v0.8.x):**
  - **OpenAI Connectivity**: `POST /openai/config/update`
  - **Ollama Connectivity**: `POST /ollama/config/update`
  - **Model Defaults**: `POST /api/v1/configs/models`
  - **UI Branding**: `POST /api/v1/settings`

* **Why REST over ENV:**
  - ✅ Handles complex structures (lists of URLs/Keys)
  - ✅ Provides immediate feedback (verification)
  - ✅ Persistent across database-only updates
  - ✅ Allows for dynamic tool/function registration
  - 🚨 **CRITICAL OPERATIONAL TRAP**: Open WebUI (v0.8+) caches connection credentials (`OPENAI_API_KEY`, `OPENAI_API_BASE_URL`) directly in its internal SQLite database upon first boot. **Updating the Kubernetes ConfigMap later will be ignored!** You must run `kubectl exec -it deployment/open-webui -n default -- python /tmp/setup.py` (after copying the modified `automate-open-webui-setup.py` to `/tmp/setup.py`) to actively overwrite these cached database values via API.

> **Note:** For a full machine-readable specification, see `deploy/k3s/core/mcp-servers/mcp-fleet.json`.

* **Quick agent setup (root quickrefs):** For an immediate, concise setup for common agents see `.github/copilot-instructions.md` (GitHub Copilot) and `CLAUDE.md` (Claude / Cline). For full configuration examples, see `.github/copilot-instructions.md` and `docs/2_how-to/integrate/MCP_Gateway_Integration_Guide.md`.

### Claude Local Inference (Native Integration)

`claude` uses Claude Max (api.anthropic.com) by default.
`claude-local` is an alias that points to the cluster LiteLLM proxy — no proxy layer, no home isolation.

```bash
# Installed on all nodes by harmonize-claude.sh:
alias claude-local='ANTHROPIC_BASE_URL=http://litellm.llama-box-system.svc.cluster.local:4000 ANTHROPIC_API_KEY=sk-no-key-required claude'
```

| Alias | Backend | Use Case |
| :--- | :--- | :--- |
| `claude` | `api.anthropic.com` (Claude Max) | Default — full capabilities |
| `claude-local` | LiteLLM → llama-box | Offline / cost-free / privacy |

* **Node harmonization modes (canonical script):**

```bash
# Canonical rollout
bash scripts/ops/harmonize-claude.sh

# Dry-run drift check (no writes)
bash scripts/ops/harmonize-claude.sh --check
```

* **Terminal profile contract (managed):**
 - File: `~/.fluxibri-terminal.sh`
 - Loader: one-time `~/.bashrc` insertion by harmonizer
 - Purpose: deterministic operator shell defaults (history tuning, `kubectl` shortcuts, pager behavior)

### Available MCP Server Tools

* **Filesystem Operations:**
 - `resources/read` - Read file contents
 - `resources/write` - Write/edit files
 - `resources/list` - List directory contents
 - `resources/delete` - Delete files

* **Web & HTTP:**
 - `fetch` - Fetch HTTP endpoints
 - `fetch/post` - POST requests
 - `fetch/head` - HEAD requests
 - `puppeteer/screenshot` - Capture webpage

* **Web Search (SearXNG):**
 - `web_search` - Privacy-preserving local search (query+lang+safesearch filters)
 - `search_health` - Check SearXNG status (uptime, engines, threads)

* **Git Operations:**
 - `git/clone` - Clone repositories
 - `git/status` - Repository status
 - `git/log` - Commit history
 - `git/commit` - Create commits

* **Database (SQLite):**
 - `sqlite/query` - Execute SQL queries
 - `sqlite/backup` - Backup database
 - `sqlite/schema` - Inspect schema

* **Knowledge & Ingestion Tracking (MCP):**
 - `check_knowledge_readiness` - Checks status of background document processing in Cognee.

### Configuration Examples

* **GitHub Copilot (VSCode `settings.json`):**

```json
{
"github.copilot.advanced": {
"mcp": {
"servers": {
"fluxibri-filesystem": {
"command": "kubectl",
"args": ["exec", "-i", "deployment/mcp-filesystem", "--", "node", "dist/index.js", "/workspace"],
"description": "Fluxibri filesystem access (workspace)"
},
"fluxibri-fetch": {
"command": "kubectl",
"args": ["exec", "-i", "deployment/mcp-fetch", "--", "python", "-m", "mcp_server_fetch"],
"description": "Fluxibri web fetch"
},
"fluxibri-git": {
"command": "kubectl",
"args": ["exec", "-i", "deployment/mcp-git", "--", "python", "-m", "mcp_server_git"],
"description": "Fluxibri git operations"
},
"fluxibri-searxng": {
"command": "kubectl",
"args": ["exec", "-i", "deployment/mcp-searxng", "--", "/app/fluxibri", "mcp", "server", "searxng"],
"description": "Fluxibri web search (SearXNG)"
}
}
}
}
}
```

* **Claude / Cline (`cline_mcp_settings.json`):**

```json
{
"mcpServers": {
"fluxibri-filesystem": {
"command": "kubectl",
"args": ["exec", "-i", "deployment/mcp-filesystem", "--", "node", "dist/index.js", "/workspace"]
},
"fluxibri-fetch": {
"command": "kubectl",
"args": ["exec", "-i", "deployment/mcp-fetch", "--", "python", "-m", "mcp_server_fetch"]
},
"fluxibri-git": {
"command": "kubectl",
"args": ["exec", "-i", "deployment/mcp-git", "--", "python", "-m", "mcp_server_git"]
},
"fluxibri-searxng": {
"command": "kubectl",
"args": ["exec", "-i", "deployment/mcp-searxng", "--", "/app/fluxibri", "mcp", "server", "searxng"]
}
}
}
```

* **Cursor / Continue.dev:**

```json
{
"mcp": {
"servers": {
"fluxibri-filesystem": {
"command": "kubectl",
"args": ["exec", "-i", "deployment/mcp-filesystem", "--", "node", "dist/index.js", "/workspace"]
}
}
}
}
```

### Testing MCP Servers

```bash
# Check router health (informational only)
curl http://mcp-router.default.svc.cluster.local:8200/health
# Output: {"status":"healthy","backends":["filesystem","fetch","git","sqlite","puppeteer"]}

# List all MCP server pods
kubectl get pods -l fluxibri.ai/component=mcp

# Manual stdio test (filesystem)
echo '{"jsonrpc":"2.0","id":1,"method":"tools/list"}' | \
kubectl exec -i deployment/mcp-filesystem -- node dist/index.js /workspace

# Manual stdio test (fetch)
echo '{"jsonrpc":"2.0","id":1,"method":"tools/list"}' | \
kubectl exec -i deployment/mcp-fetch -- python -m mcp_server_fetch

# Manual stdio test (git)
echo '{"jsonrpc":"2.0","id":1,"method":"tools/list"}' | \
kubectl exec -i deployment/mcp-git -- python -m mcp_server_git

# Smoke tests (automated)
make -C deploy/k3s mcp-test
```

### Deployment

```bash
# Deploy all MCP servers + router
kubectl apply -k deploy/k3s/core/mcp-servers/

# Check status
kubectl get deployments -l app=mcp-*
kubectl get services -l app=mcp-*

# View router logs
kubectl logs -f -l app=mcp-router

# Scale individual servers
kubectl scale deployment mcp-filesystem --replicas=3
kubectl scale deployment mcp-router --replicas=2
```

### SOTA Best Practices (2026)

* **Microservices Architecture:**
 - Each MCP server is independent (Kubernetes Deployment)
 - Router is simple proxy (minimal code to maintain)
 - Failure of one server doesn't break others
 - Each server can scale independently

* **Official Implementations:**
 - Use Anthropic MCP servers (maintained upstream)
 - Community servers for specialized tasks
 - Avoid custom gateway complexity
 - Security updates from official sources

* **High Availability:**
 - Router: 2-3 replicas with pod anti-affinity
 - Each server: 1+ replicas (scale as needed)
 - Health checks (liveness/readiness probes)
 - Auto-restart on crash

* **Security:**
 - No authentication for internal cluster (trusted network)
 - TLS for registry (see Registry TLS Guide)
 - Pod security standards: restricted
 - Non-root user (UID 1000)

* **Configuration as Code:**
 - All deployments in version control
 - Resource requests/limits defined
 - No manual changes to pods
 - GitOps-friendly (Fluxibri, ArgoCD)



### Quick Reference

> **⚡ Fast Commands:** Use the **`fluxibri`** CLI (unified Go binary) for all cluster operations.

```bash
# Unified Command Groups (SOTA 2026)
fluxibri inference [ask|model|status|voice]
fluxibri hardware  [monitor|nodes|energy|quotas|autoscale]
fluxibri deployment [deploy|undeploy]
fluxibri cluster    [services]

# Common operations
fluxibri inference ask "What is the cluster status?"
fluxibri hardware monitor
fluxibri hardware quotas    # Prevent OOM (Issue 3338)
fluxibri hardware autoscale # Monitor scaling (KEDA/HPA)
```

### Kubectl Remote Access (Canonical DX Pattern)

* **Problem:** K3s uses self-signed certificates. Remote kubectl fails with TLS errors.

* **Solution (SOTA 2026):**

```bash
# Fetch fresh kubeconfig with insecure-skip-tls-verify
# Replace <user> with your SSH username (e.g., cpu-worker)
# Replace <control-plane-ip> with your control plane IP (e.g., from CLUSTER_STATE.md)
ssh <user>@<control-plane-ip> 'sudo cat /etc/rancher/k3s/k3s.yaml' | \
sed 's/127.0.0.1/<control-plane-ip>/g' | \
sed 's|certificate-authority-data:|insecure-skip-tls-verify: true\n    #certificate-authority-data:|' \
> ~/.kube/config

# Verify
kubectl cluster-info
kubectl get nodes  # All nodes should be Ready
```

* **Why This Pattern?**

 - ✅ Standard for self-signed K3s in trusted LANs
 - ✅ No manual CA installation on every machine
 - ✅ Works across all 7 nodes (script available: `/tmp/update-kubeconfig-all-nodes.sh`)
 - ✅ Fresh credentials on every fetch (no stale certs)

* **Cluster-Wide Deployment:**

```bash
# Update all 7 nodes (automated script)
bash /tmp/update-kubeconfig-all-nodes.sh
```

* **Node Usernames:**

Configure your SSH usernames in your environment. Example setup:
 - Control plane and workers: Use consistent username across nodes
 - GPU nodes (e.g., Jetson): May have different username

* **DO NOT:**

 - ❌ Use SSH to deploy (defeats DX, not scalable)
 - ❌ Hardcode certificate-authority-data (breaks on cert rotation)
 - ❌ Skip this setup (breaks all kubectl commands)

* **The canonical deployment workflow is:**

```bash
# From ANY machine with kubeconfig (not just control-plane)
kubectl apply -k deploy/k3s/core/
kubectl apply -k deploy/k3s/apps/
kubectl get pods -A
```

### Standard Deployment Pattern (DRY)

**🚨 CRITICAL:** Always use the `fluxibri` CLI for building and deploying new services.

```bash
# Canonical way to deploy (builds multi-arch + pushes + applies manifests)
fluxibri deployment deploy <service-name>

# Manual bypass is STRICTLY PROHIBITED unless debugging the CLI itself.
```

```bash
# All deployments use Kustomize (no raw kubectl apply)
kubectl apply -k ./deploy/k3s/core/
kubectl apply -k ./deploy/k3s/apps/
kubectl apply -k ./deploy/k3s/llama-box/

# Or use Makefile targets (preferred)
make deploy-core
make deploy-apps
make deploy-llama-box
```

### Building Images (Multi-Arch, SOTA)

```bash
# Setup distributed buildkit (one-time)
bash scripts/setup-distributed-buildkit.sh

# Build multi-arch image (AMD64 + ARM64)
bash scripts/build-example-multiarch.sh

# Or manual
docker buildx build \
 --platform linux/amd64,linux/arm64 \
 -t registry.registry.svc.cluster.local:5000/myapp:latest \
 --push \
.
```

* **Key Files:**
 - `scripts/setup-distributed-buildkit.sh` - Cluster-wide buildkit setup
 - `scripts/build-example-multiarch.sh` - Example build workflow
 - `images/llama-cpp/build.sh` - GPU-optimized multi-arch build

 ---

## 📝 Configuration Management (DRY)

### Single Source of Truth Pattern

* **DO THIS (DRY):**
```yaml
# deploy/k3s/config-global.yaml
registry:
url: "registry.registry.svc.cluster.local:5000"

# Then reference in Kustomization
images:
 - name: llama-box
newName: $(REGISTRY_URL)/llama-box
newTag: latest
```

* **DON'T DO THIS (Violates DRY):**
```yaml
# deployment.yaml
image: registry.registry.svc.cluster.local:5000/llama-box:latest

# another-deployment.yaml
image: registry.registry.svc.cluster.local:5000/llama-box:latest

# Result: 180 files with hardcoded registry URLs
```

### Viper Configuration Pattern (Go Services)

```go
// CORRECT (DRY)
registry := viper.GetString("registry.url")
image := fmt.Sprintf("%s/llama-box:latest", registry)

// WRONG (Violates DRY)
image := "registry.registry.svc.cluster.local:5000/llama-box:latest"

// VERY WRONG (Bypasses Viper)
registry := os.Getenv("REGISTRY_URL")
```

* **Configuration Hierarchy:**
1. Environment variables (highest priority)
2. `.env.local` (local overrides, gitignored)
3. `config.toml` (service-specific)
4. `.env` (defaults, tracked in git)

 ---

## 🏷️ Labels & Annotations (SOTA)

### Standard Kubernetes Labels (Use Everywhere)

```yaml
# ALL resources must have these labels
metadata:
labels:
app.kubernetes.io/name: llama-box
app.kubernetes.io/version: "1.0.0"
app.kubernetes.io/component: inference
app.kubernetes.io/part-of: fluxibri
app.kubernetes.io/managed-by: kustomize
```

### Fluxibri Custom Labels

```yaml
# GPU targeting (Standard Labels)
fluxibri.ai/gpu-enabled: "true"
fluxibri.ai/gpu-type: "amd-rocm"  # or nvidia-tegra, qualcomm-adreno

# Canonical Resource Keys (Standardized)
# Use these in resources.limits to ensure proper device plugin allocation
amd.com/gpu: 1
nvidia.com/gpu: 1

# Architecture
fluxibri.ai/architecture: "amd64"  # or arm64

# Tier (for resource allocation)
fluxibri.ai/tier: "gpu"  # or minimal, small, medium, large
```

### Annotations (Monitoring, Documentation)

```yaml
metadata:
annotations:
prometheus.io/scrape: "true"
prometheus.io/port: "8000"
fluxibri.ai/documentation: "https://docs.fluxibri.ai/llama-box"
fluxibri.ai/backup-policy: "daily"
```

 ---

## 🔧 Resource Management (DRY)

### Tiered Resource Templates

* **Source:** `deploy/k3s/config-global.yaml`

```yaml
resources:
tiers:
minimal:  # Base services (cleanup, baseline)
requests: {cpu: 10m, memory: 32Mi}
limits: {cpu: 100m, memory: 128Mi}

small:  # Lightweight services
requests: {cpu: 100m, memory: 256Mi}
limits: {cpu: 500m, memory: 1Gi}

medium:  # Standard applications
requests: {cpu: 500m, memory: 1Gi}
limits: {cpu: 2, memory: 4Gi}

large:  # Heavy workloads
requests: {cpu: 2, memory: 4Gi}
limits: {cpu: 8, memory: 16Gi}

gpu:  # GPU-accelerated
requests: {cpu: 1, memory: 4Gi}
limits: {cpu: 16, memory: 32Gi}
```

* **Usage (DRY):**
```yaml
# Reference tier in deployment
spec:
template:
metadata:
labels:
fluxibri.ai/tier: gpu
spec:
containers:
 - name: llama-box-server-performance
# Resources pre-configured for the tier in server-performance.yaml
resources:
requests:
cpu: 1
memory: 4Gi
limits:
cpu: 16
memory: 32Gi
```

 ---

## 🐳 Registry Management (SOTA)

### Registry Configuration (Single Source)

* **HTTP Registry (January 2026):**

 - **Internal Access:** `registry.registry.svc.cluster.local:5000`
 - **External Access:** NodePort (see `deploy/k3s/config-global.yaml` for current IPs)
 - **Namespace:** `registry`
 - **Authentication:** None (trusted LAN)
 - **TLS:** Disabled (Internal HTTP mirror)

> **Note:** Values below sourced from `deploy/k3s/config-global.yaml` — check that file for current IPs.

```yaml
# deploy/k3s/core/system/registries.yaml (canonical config)
mirrors:
  "registry.registry.svc.cluster.local:5000":    # Canonical DNS
    endpoint:
      - "http://<ClusterIP>:5000"                 # ClusterIP from config-global.yaml
  "192.168.1.12:30500":                          # External NodePort
    endpoint:
      - "http://<ClusterIP>:5000"                 # ClusterIP from config-global.yaml
  "localhost:5000":                             # Local dev access
    endpoint:
      - "http://<ClusterIP>:5000"                 # ClusterIP from config-global.yaml
```

### Image Reference Pattern (DRY)

* **For CronJobs & Internal Services:**
```yaml
# Use ClusterIP for reliable internal pulls
image: registry.registry.svc.cluster.local:5000/fluxibri/cluster-maintenance:latest
```

* **For External Builds/Pushes:**
```yaml
# Use NodePort for external access
image: registry.registry.svc.cluster.local:5000/fluxibri/myapp:latest
```

### Common Operations

```bash
# Status
make registry-status

# List images (external)
curl http://registry.registry.svc.cluster.local:5000/v2/_catalog | jq

# Push via port-forward (when NodePort blocked)
kubectl port-forward -n registry deployment/registry 9999:5000 &
docker tag myapp:latest localhost:9999/fluxibri/myapp:latest
docker push localhost:9999/fluxibri/myapp:latest

# Cleanup
make registry-cleanup

# Backup
kubectl exec -n registry deployment/registry -- \
tar czf - /var/lib/registry > registry-backup-$(date +%Y%m%d).tar.gz
```

### Multi-Arch Build Pattern (KISS)

```bash
# One-liner: setup + build + push
cd deploy/k3s && \
make build-setup
```

* **Full Documentation:**
 - `docs/2_how-to/guides/Multi_Arch_Build.md` (recommended 5-minute setup)

 ---

## 🔍 Monitoring & Observability (SOTA)

### Monitoring Stack

```yaml
Prometheus:
 - Scrape interval: 30s
 - Retention: 15 days
 - Targets: All services with prometheus.io/scrape=true

Grafana:
 - Dashboards: ConfigMap-backed
 - Data source: Prometheus
 - Theme: Dark (default)

Kepler:
 - Energy monitoring: All 7 nodes
 - Update interval: 5s
 - Per-pod power attribution
```

### Common Monitoring Commands

```bash
# Cluster metrics
make metrics

# Service logs
make logs-prometheus
make logs-kepler

# Top consumers
kubectl top pods -A --sort-by=memory | head -20
kubectl top nodes
```

 ---

## 🧪 Testing & Validation (SOTA)

### Pre-Deployment Validation

```bash
# 1. Validate YAML syntax
make validate

# 2. Dry-run (show what would change)
make diff

# 3. Verify no syntax errors
kubectl apply --dry-run=client -k ./deploy/k3s/llama-box/
```

### Post-Deployment Health Checks

```bash
# Full health check
make health

# Quick status
make status

# Test APIs
curl http://llama-box-server.llama-box-system.svc.cluster.local:8080/health  # llama.cpp API
curl http://registry.registry.svc.cluster.local:5000/v2/_catalog  # Registry
```

### Testing APIs (OpenAI-Compatible)

```bash
# llama.cpp inference
curl -X POST http://llama-box-server.llama-box-system.svc.cluster.local:8080/v1/chat/completions \
 -H "Content-Type: application/json" \
 -d '{
"model": "llama-3.2-3b",
"messages": [{"role": "user", "content": "Hello"}]
}'

# List models
curl http://llama-box-server.llama-box-system.svc.cluster.local:8080/v1/models

# Health check
curl http://llama-box-server.llama-box-system.svc.cluster.local:8080/health
```

 ---

## 📚 Documentation (Diátaxis Framework)

### Structure (SOTA)

```
docs/
├── 1_tutorials/       # Learning-oriented (new users)
├── 2_how-to/          # Task-oriented (solve problems)
├── 3_reference/       # Information-oriented (lookup)
├── 4_explanation/     # Understanding-oriented (concepts)
├── 5_development/     # Developer guides
├── 6_business/        # Business/product docs
└── 7_archive/         # Historical documents
```

### Front Matter (Mandatory)

```yaml
 ---
title: "Document Title"
summary: "One-line description"
updated: 2026-01-06
 ---
```

### Documentation Update Checklist

```bash
# 1. Update relevant docs
vi docs/2_how-to/...

# 2. Update CHANGELOG.md
vi CHANGELOG.md

# 3. Update AGENTS.md (if architecture changed)
vi AGENTS.md

# 4. Update copilot instructions (if workflows changed)
vi .github/copilot-instructions.md

# 5. Keep single-source docs only
#    - Canonical locations: see docs/5_development/Documentation_Sources.md
#    - Fold ad-hoc status markdown into the canonical doc; archive superseded files under docs/7_archive/ with a date suffix.

# 5. Archive old docs (if superseded)
mv docs/old.md docs/7_archive/old_2026-01-06.md
```

 ---

## 🗂️ Key Files & Directories (DRY)

### Configuration (Single Source of Truth)

| File | Purpose |
|------|---------|
| `deploy/k3s/config-global.yaml` | **MASTER CONFIG** - All cluster settings |
| `deploy/k3s/Makefile` | Deployment automation (DRY workflows) |
| `deploy/k3s/base/kustomization.yaml` | Base Kustomize configuration |
| `.env` | Production defaults (tracked) |
| `.env.local` | Local overrides (gitignored) |

### Infrastructure as Code (Kubernetes)

| Directory | Purpose |
|-----------|---------|
| `deploy/k3s/core/` | Essential services (monitoring, networking, storage) |
| `deploy/k3s/apps/` | User applications (Open WebUI, n8n) |
| `deploy/k3s/llama-box/` | Inference stack (llama.cpp Server + Workers) |
| `deploy/k3s/iac/` | Automation (cleanup CronJob, baseline DaemonSet) |
| `deploy/k3s/tekton/` | CI/CD pipelines |

### Documentation (Diátaxis)

| Directory | Purpose |
|-----------|---------|
| `docs/1_tutorials/` | Step-by-step learning |
| `docs/2_how-to/` | Task-specific guides |
| `docs/3_reference/` | Command/API reference |
| `docs/4_explanation/` | Conceptual docs |

### Scripts (Consolidated)

| Script | Purpose |
|--------|---------|
| `scripts/setup-distributed-buildkit.sh` | Buildkit cluster setup |
| `scripts/build-example-multiarch.sh` | Multi-arch build example |
| `scripts/ops/audit_gdpr.sh` | Compliance audit |
| `scripts/ops/cluster-doctor.sh` | Cluster health diagnostics |

 ---

## 🔒 Security & Compliance (SOTA)

### Pod Security Standards

```yaml
# All namespaces use restricted standard
apiVersion: v1
kind: Namespace
metadata:
name: default
labels:
pod-security.kubernetes.io/enforce: restricted
pod-security.kubernetes.io/audit: restricted
pod-security.kubernetes.io/warn: restricted
```

### Network Policies (Zero-Trust)

```yaml
# Default deny + explicit allow
features:
networkPolicies:
enabled: true
defaultDeny: false  # Gradual migration to true
```

### GDPR Compliance

```bash
# Before committing
bash scripts/ops/audit_gdpr.sh

# Check for PII leakage
grep -ri "email\|phone\|ssn" . --exclude-dir=.git
```

 ---

## 🛠️ Troubleshooting (Quick Reference)

### Common Issues

| Problem | Solution |
|---------|----------|
| Pod stuck in ImagePullBackOff | Check registry: `make registry-status` |
| llama.cpp not responding | Restart: `make restart-llama-box` |
| DNS not resolving | Check CoreDNS: `kubectl get pods -n kube-system -l k8s-app=kube-dns` |
| High CPU usage | Check metrics: `make metrics` |
| Disk full | Run cleanup: `kubectl apply -f deploy/k3s/iac/cleanup-cronjob.yaml` |

### Debug Commands

```bash
# Check cluster health
make health

# View resource usage
make metrics

# Check specific service
kubectl get pods -n llama-box-system -o wide
kubectl logs -f -n llama-box-system -l app=llama-box-server

# Dry-run deployment
make diff

# Validate manifests
make validate
```

 ---

## 📊 Performance Baselines (SOTA)

### Cluster Metrics (January 2026)

```yaml
Nodes: 7 (all Ready)
CPU: 3% average, 84% peak (GPU node during inference)
Memory: 27% average, 4.3GB total cluster usage
Disk: 70% peak (Node 37), <30% others

Pods: ~60 running (essential services only)
Status: All Ready, no evictions
Memory: 259-701Mi per llama.cpp pod
Largest: Grafana 959Mi, Prometheus 863Mi

Network: <2ms latency (local)
Bandwidth: 1Gbps (LAN)
Optimization: 6-layer bare metal tuning
```

### Build Performance

```yaml
Multi-Arch Builds:
AMD64: Native on x86 nodes (fast)
ARM64: Native on ARM nodes (fast)
Cross-compile: Avoid (10x slower)

Cache Hits:
First build: 5-10 minutes
Cached rebuild: 30-60 seconds

Registry:
Pull speed: 100-500 MB/s (LAN)
Push speed: 50-200 MB/s (LAN)
```

 ---

## 🚨 Emergency Procedures

### Cluster Unresponsive

```bash
# 1. Check node status
kubectl get nodes

# 2. Restart critical services
kubectl rollout restart deployment/coredns -n kube-system
kubectl rollout restart deployment/traefik -n kube-system

# 3. Check control plane
# Replace <user> with your SSH username (e.g., cpu-worker)
# Replace <control-plane-ip> with your control plane IP (see CLUSTER_STATE.md)
ssh <user>@<control-plane-ip> "sudo systemctl status k3s"
```

### Pod Crash Loop

```bash
# 1. Get logs
kubectl logs -f <pod-name>

# 2. Describe pod
kubectl describe pod <pod-name>

# 3. Check events
kubectl get events --sort-by=.metadata.creationTimestamp

# 4. Force restart
kubectl delete pod <pod-name>
```

### Registry Down

```bash
# 1. Check registry pod
kubectl get pods -n registry

# 2. Restart registry
kubectl rollout restart deployment/registry -n registry

# 3. Verify accessibility
curl http://registry.registry.svc.cluster.local:5000/v2/_catalog
```

 ---

## 🛠️ Operational Tasks (SOTA 2026)

### SSH Access to Nodes

```bash
# SSH with key-based auth (required for operational tasks)
ssh -i ~/.ssh/id_ed25519 <user>@<node-ip>

# Common node IPs (see CLUSTER_STATE.md):
# - fluxibriserver: 192.168.1.12
# - pi-worker-1: 192.168.1.10
# - control-plane: 192.168.1.12 (raspillm8850)

# Example: Fix corrupted model file on fluxibriserver
ssh -i ~/.ssh/id_ed25519 codeai@192.168.1.12 "sudo rm -f /var/lib/llama-box-models/llama-box/qwen2.5-7b-instruct-q4_k_m.gguf"
```

### Model File Management

```bash
# Check model files on a node
kubectl exec -n llama-box-system deployment/llama-box-distributed -c init-model-cache -- ls -la /models/llama-box/

# Or directly on host (requires SSH)
ssh -i ~/.ssh/id_ed25519 codeai@192.168.1.12 "ls -la /var/lib/llama-box-models/llama-box/"

# Remove corrupted/zero-byte files
ssh -i ~/.ssh/id_ed25519 codeai@192.168.1.12 "sudo rm -f /var/lib/llama-box-models/llama-box/<corrupted-file.gguf>"

# Download model from HuggingFace
ssh -i ~/.ssh/id_ed25519 codeai@192.168.1.12 "cd /var/lib/llama-box-models/llama-box && wget -O <model>.gguf.tmp '<HF-URL>' && mv <model>.gguf.tmp <model>.gguf"
```

### Debugging Model Loading Issues

```bash
# Check which model is configured
kubectl get configmap model-tier-selection -n llama-box-system -o jsonpath='{.data.heavy}'

# Check heavy tier logs
kubectl logs -n llama-box-system -l tier=distributed --tail=50

# Check init container (model download)
kubectl logs -n llama-box-system -l tier=distributed -c init-model-cache

# Common errors:
# - "tensor data is not within file bounds" = corrupted model file
# - "model not found" = file path mismatch in ConfigMap
```

### Heavy Tier Deployment (Tool-Calling)

```bash
# 1. Ensure model exists on target node
ssh -i ~/.ssh/id_ed25519 codeai@192.168.1.12 "ls -la /var/lib/llama-box-models/llama-box/Qwen2.5-7B-Instruct-Q4_K_M.gguf"

# 2. Apply ConfigMap changes
kubectl apply -f deploy/k3s/llama-box/models/model-tier-selection.yaml

# 3. Apply deployment changes
kubectl apply -f deploy/k3s/llama-box/server-distributed.yaml

# 4. Restart pod
kubectl rollout restart deployment/llama-box-distributed -n llama-box-system

# 5. Monitor
kubectl logs -n llama-box-system -l tier=distributed -f
```

---

## 📖 Additional Resources

### Documentation Links

 - **Full Build Guide:** `docs/2_how-to/guides/Multi_Arch_Build.md`
 - **Cluster State:** `deploy/k3s/CLUSTER_STATE.md`
 - **Architecture Concepts:** `docs/4_explanation/architecture/ARCHITECTURE_CONCEPTUAL.md`

### External References

 - **Kubernetes Best Practices:** https://kubernetes.io/docs/concepts/configuration/overview/
 - **Kustomize:** https://kustomize.io/
 - **Buildkit:** https://github.com/moby/buildkit
 - **Diátaxis Framework:** https://diataxis.fr/

 ---

## 🔄 Maintenance Schedule

### Daily (Automated)

```yaml
02:00 - Registry backup (CronJob)
03:00 - Prometheus backup (CronJob)
04:00 - Grafana dashboard sync
```

### Weekly (Automated)

```yaml
Sunday 02:00 - Cleanup CronJob
 - Delete failed pods
 - Delete completed jobs
 - Delete orphaned ReplicaSets
```

### Monthly (Manual)

```bash
# Update image versions
vi deploy/k3s/config-global.yaml

# Rebuild all images
make build-all

# Deploy updates
make deploy

# Verify health
make health
```

 ---

## 🗺️ Roadmap: Phase 2 - Operational Intelligence (2026 Q1-Q2)

Following the successful stabilization of the distributed inference stack, the project moves towards autonomous and resilient operations.

### 1. ⚡ Automated Energy Steering (DONE)
- **Goal**: Transition from passive monitoring to active workload steering based on Kepler energy metrics.
- **Implementation**: `energy-scheduler` controller implemented (Go). Monitors Kepler/Prometheus and acts via Orchestrator `SetEnergyMode` gRPC.
- **Manual Control**: `fluxibri energy set [eco|performance]`
- **Status**: ✅ Active

### 2. 🌐 resilient Mesh Networking (Netbird)
- **Goal**: Abstract heterogeneous network topologies (LAN/Wi-Fi/Cloud) into a single encrypted peer-to-peer overlay.
- **Benefits**: Improved RPC reliability for Distributed llama-box, especially on weak Wi-Fi nodes (raspillm/pi-worker).
- **Priority**: Medium

### 3. 🏗️ GitOps & CI/CD (Tekton)
- **Goal**: Full automation of multi-arch builds (AMD64/ARM64) and canary deployments.
- **Implementation**: Tekton pipelines triggered by registry pushes or git tags.
- **Priority**: Medium

### 4. 🛡️ Zero-Trust Hardening
- **Goal**: Implement `defaultDeny: true` across all namespaces with explicit NetworkPolicies.
- **Safety**: Ensure protected RPC internal traffic between llama-box server and workers.
- **Priority**: High

 ---

## ✅ Agent Checklist (Before Committing)

```bash
# 1. Validate
make validate

# 2. Test
make diff

# 3. Documentation
vi CHANGELOG.md
vi docs/...

# 4. Compliance
bash scripts/ops/audit_gdpr.sh

# 5. Pre-commit
make precommit

# 6. Commit
git add .
git commit -m "feat: <description>"
git push
```

 ---

* **Last Updated:** 2026-03-16
* **Version:** 2.8.0 (RAM Investigation & UX Edition)
* **Cluster Status:** Harmonized, 7 nodes, all healthy
* **LLM Stack:** llama.cpp (migriert von EXO)
* **Key Findings:** 0.5B is max for 16GB RAM, tool-calling requires 3B+
* **Next Review:** 2026-04-15
