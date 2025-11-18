# Fluxibri Core - Comprehensive Configuration Inventory
**Generated**: 2025-11-09  
**Scope**: Complete codebase analysis for Open WebUI, n8n, ComfyUI, KubeAI integration

---

## EXECUTIVE SUMMARY

### What Exists
- **Open WebUI**: Fully integrated via KubeAI ingress (Phase 1 complete)
- **n8n Automation**: K3s manifest available, PostgreSQL backend configured
- **ComfyUI**: K3s deployment template (GPU-ready, not deployed)
- **KubeAI**: Kubernetes-native distributed inference with 8 models
- **Environment Configuration**: Three-tier hierarchy (.env, .env.local, docker-compose overrides)

### What's Missing/Inconsistent
- **Registry Issue**: localhost:5000 in .env.local (should be 192.168.1.13:5000 for multi-node)
- **KUBEAI_ENDPOINT Fragmentation**: Variable scattered across files (3 different locations)
- **Hardcoded Service Names**: Docker Compose uses both localhost and service names
- **Documentation Drift**: 50+ references to old IP ranges (192.168.2.x, now 192.168.1.x)
- **Missing IaC Templates**: No complete Helm values for production deployment

---

## 1. OPEN WEBUI CONFIGURATION

### Location & Files
```
/home/codeai/fluxibri_core/deploy/k3s/bases/openwebui/openwebui-config-seed.json    (Kustomize-managed DB seed)
/home/codeai/fluxibri_core/deploy/k3s/bases/openwebui/open-webui-config-seed-job.yaml (Seed Job wiring)
/home/codeai/fluxibri_core/deploy/k3s/bases/openwebui/open-webui-pipelines-pvc.yaml   (Pipelines storage)
/home/codeai/fluxibri_core/deploy/configs/open-webui-config.json                     (Legacy JSON template for Compose)
/home/codeai/fluxibri_core/deploy/k3s/ingress-openwebui.yaml                         (Ingress)
/home/codeai/fluxibri_core/deploy/k3s/kubeai-values-open-webui-enhanced.yaml         (Helm)
/home/codeai/fluxibri_core/.env.example                                              (Line 179-221, 978-1350)
/home/codeai/fluxibri_core/.env                                                      (Line 179-221, 978-1350)
```

### Endpoints & Configuration
| Component | Type | Current Value | Environment |
|-----------|------|---------------|-------------|
| **UI Access** | HTTP/TLS | https://openwebui.fluxibri.lan | Ingress (TLS) |
| **API Backend** | OpenAI-compatible | https://kubeai.fluxibri.lan/openai/v1 | KubeAI |
| **Web Search** | SearxNG | https://searxng.fluxibri.lan/search | Ingress |
| **Port Mapping** | Docker Compose | localhost:3000 | dev (external 8080) |
| **Database** | SQLite | sqlite:////app/backend/data/webui.db | Persistent volume |

### Configuration Details

**openwebui-config-seed.json** (Kustomize base):
```json
{
  "ui": {
    "enable_raptor_mini_preview": true,
    "enable_signup": false
  },
  "providers": {
    "kubeai": {
      "type": "openai",
      "name": "KubeAI",
      "base_url": "http://kubeai.kubeai-system.svc.cluster.local/openai/v1",
      "api_key": ""
    }
  },
  "models": [
    {
      "name": "raptor-mini",
      "meta": {
        "provider": "openai",
        "provider_model_id": "qwen2.5:1.5b-instruct-q4_K_M",
        "provider_name": "kubeai"
      },
      "params": {
        "context_window": 16384
      }
    }
  ]
}
```

**open-webui-config.json** (Legacy manual template):
```json
{
  "enable_openai_api": true,
  "openai_api_base_url": "https://kubeai.fluxibri.lan/openai/v1",
  "openai_api_key": "not-used",
  "default_models": ["llmd-micro", "llmd-small", "llmd-big", "llmd-coding", "llmd-ocr"],
  "web_search_engine": "searxng",
  "web_search_searxng_base_url": "https://searxng.fluxibri.lan/search"
}
```

**Environment Variables** (.env):
```bash
OPEN_WEBUI_IMAGE=ghcr.io/open-webui/open-webui:main
OPEN_WEBUI_PORT=3000
OPENAI_API_KEY=dummy
WEBUI_NAME="Fluxibri llm-d Gateway"
WEBUI_SECRET_KEY=change-this-secret-key-in-production  # SECURITY: Must override in .env.local
DATABASE_URL=sqlite:////app/backend/data/webui.db
ENABLE_RAG_WEB_SEARCH=true
RAG_WEB_SEARCH_ENGINE=searxng
SEARXNG_QUERY_URL=http://searxng:8080/search?q=<query>  # Docker Compose only
DEFAULT_MODELS=llmd-micro,llmd-small,llmd-big
```

**Docker Compose Override**:
```yaml
# deploy/compose/docker-compose.yml (lines 200-250)
open-webui:
  image: ghcr.io/open-webui/open-webui:main
  ports:
    - "3000:8080"
  environment:
    OPENAI_API_BASE_URL: "http://api_server:8100/v1"  # Phase 1 (direct to API server)
```

### Discrepancies Found

| Issue | Location | Current | Expected | Impact |
|-------|----------|---------|----------|--------|
| **API Base URL Mismatch** | docker-compose vs K3s | `http://api_server:8100/v1` vs `https://kubeai.fluxibri.lan/openai/v1` | Unified endpoint | Docker Compose incompatible with K3s |
| **SEARXNG_QUERY_URL** | .env line 220 | Uses HTTP service name `searxng:8080` | Use HTTPS ingress `searxng.fluxibri.lan` | Docker Compose works, K3s needs override |
| **Port Mapping** | Inconsistent | 3000 vs 8080 vs host mapping | Document clearly | Confusion in deployment |
| **Secret Key** | .env line 999 | Hardcoded default | Override in .env.local | SECURITY RISK |

#### Session Integration (Open WebUI · n8n · ComfyUI)
- The unified `session_id` contract (see `docs/3_reference/api-reference.md`) now governs all three services: ULID format, Redis storage (`session:<channel>:<id>`), 1-hour default TTL, and Prometheus metrics tagged with hashed IDs for observability.
- Open WebUI threads forward `conversation_id` to the KubeAI gateway automatically; n8n workflows propagate the same ID from webhook triggers into their HTTP Request nodes; ComfyUI embeds it under `extra_pnginfo.session_id` so image artifacts map back to the originating chat.
- Operators should keep Open WebUI DB retention (7 days) and n8n execution retention aligned with the Redis TTL to avoid orphaned session references.
- For KubeAI-only stacks (Open WebUI + n8n + ComfyUI clients), the CLI now skips `libllama.a` prerequisite checks unless `FLUXIBRI_BACKEND=llama.cpp`, so we no longer need to build llama.cpp just to run the OpenAI-compatible API. Running `./fluxibri up --quick --non-interactive` succeeds once Redis/KubeAI endpoints are reachable, even if `scripts/setup_llama_cpp.sh` was never executed.

#### Verification (2025-11-17)
- Ran `make kustomize-lint` to confirm the Open WebUI base plus dev/prod overlays stay valid after the consolidation work. Both overlays produced 58 resources (47 valid, 0 invalid/errors, 11 skipped) via kubeconform, so the declarative IaC approach remains healthy.

---

## 2. N8N AUTOMATION INTEGRATION

### Location & Files
```
/home/codeai/fluxibri_core/deploy/k3s/n8n.yaml               (Complete K3s manifest)
/home/codeai/fluxibri_core/.env.example                       (Lines 45-51)
/home/codeai/fluxibri_core/.env                               (Lines 45-51)
/home/codeai/fluxibri_core/.env.local                         (Lines 120-131) 
/home/codeai/fluxibri_core/docs/how-to/n8n_*.md              (3 guides)
```

### Deployment Status
- **K3s Manifest**: ✅ COMPLETE (PostgreSQL + n8n + Ingress)
- **Environment Variables**: ✅ COMPLETE (DB credentials, encryption key)
- **Ingress**: ✅ COMPLETE (n8n.fluxibri.lan, port 5678)
- **Integration with KubeAI**: ⚠️ PARTIAL (documented, not tested)

### Endpoints & Configuration
| Component | Type | Current Value | Notes |
|-----------|------|---------------|-------|
| **n8n UI** | HTTPS | https://n8n.fluxibri.lan | Traefik ingress |
| **n8n Port** | Internal | 5678 | ClusterIP service |
| **PostgreSQL** | Internal | postgres-n8n:5432 | ClusterIP service |
| **DB Credentials** | Secret | n8n-postgres-secret | Kubernetes secret |
| **n8n Host** | DNS | n8n.fluxibri.lan | Environment variable |

### Configuration Details

**n8n.yaml** (K3s Manifest):
```yaml
# PostgreSQL Secret
N8N_POSTGRES_PASSWORD: "Ham2025c0deA1"
DB_POSTGRESDB_HOST: "postgres-n8n"
DB_POSTGRESDB_PORT: "5432"

# n8n Encryption & Auth
N8N_ENCRYPTION_KEY: "8f7d9c3b2a1e5f6d8c7b9a3e5f7d9c2b1a4e6f8d"
N8N_BASIC_AUTH_USER: "fluxibri"
N8N_BASIC_AUTH_PASSWORD: "Ham2025c0deA1"
N8N_HOST: "n8n.fluxibri.lan"
WEBHOOK_URL: "http://n8n.fluxibri.lan/"
```

**.env Configuration**:
```bash
N8N_DB_USER=n8n
# N8N_DB_PASSWORD=                    # Overridden by secret in K3s
N8N_BASIC_AUTH_USER=fluxibri
# N8N_BASIC_AUTH_PASSWORD=            # Overridden by secret in K3s
# N8N_ENCRYPTION_KEY=                 # Overridden by secret in K3s
```

**.env.local Configuration**:
```bash
N8N_DB_PASSWORD=Yz37YCuiHqNDPuVcx9cJ3JEGg6NNUSnBEVzmQ2ZA8tEJNzUCGetJiw
N8N_BASIC_AUTH_PASSWORD=D9PS2hCGAgPN8CJ7qMPTH8dAKJ9zidxRUML7iaXGLUKPn21zK9ssg
N8N_ENCRYPTION_KEY=bhZvRkTCwKkOZVFMT7KVh65Yvdb4p9qlAf55GyCigXLpjxPOE8BQ9rJeY2pDVTlHtkdv4sQ1WwMlfGc5LcMhSiwOI4ocXkgk
```

### KubeAI Integration Points
- **Webhook URL**: Can trigger KubeAI models via REST API
- **Models Available**: All 8 KubeAI models (via https://kubeai.fluxibri.lan/openai/v1)
- **Documentation**: See `docs/how-to/n8n_KubeAI_Workflow.md`

### Discrepancies Found
| Issue | Location | Current | Expected | Impact |
|-------|----------|---------|----------|--------|
| **Password Storage** | Both .env files | Passwords duplicated in two places | Secret management tool | Maintenance burden |
| **K3s vs Docker Compose** | No Docker Compose manifest | Not available | Should create | Can't test locally |
| **Model Naming** | n8n docs | Generic "llm models" | Specific model IDs (llmd-micro, etc.) | Documentation gap |

---

## 3. COMFYUI DEPLOYMENT

### Location & Files
```
/home/codeai/fluxibri_core/deploy/k3s/comfyui-gpu.yaml           (K3s manifest)
/home/codeai/fluxibri_core/deploy/k3s/comfyui-test-workflow.json (Sample workflow)
/home/codeai/fluxibri_core/.env.example                           (No direct config)
```

### Deployment Status
- **K3s Manifest**: ✅ COMPLETE (ROCm, GPU-ready, commented)
- **Integration with Open WebUI**: ⚠️ DOCUMENTED BUT NOT TESTED
- **Model Storage**: ⚠️ 50GB PVC allocated but not pre-populated
- **GPU Support**: ⚠️ Conditional - requires AMD GPU hardware

### Endpoints & Configuration
| Component | Type | Current Value | Status |
|-----------|------|---------------|--------|
| **ComfyUI URL** | HTTPS | https://comfyui.fluxibri.lan | Template (not deployed) |
| **ComfyUI Port** | Internal | 8188 | Service definition ready |
| **GPU Device** | AMD ROCm | amd.com/gpu: 1 | Commented out |
| **Model Storage** | PVC | 50Gi local-path | Allocated, not populated |
| **Image** | yanwk/comfyui-boot | rocm tag | ROCm-enabled |

### Configuration Details

**comfyui-gpu.yaml** (K3s Manifest - NOT DEPLOYED):
```yaml
# GPU Hardware
nodeSelector:
  gpu: amd-rocm           # COMMENTED OUT - requires GPU hardware

# Model Storage
spec:
  requests:
    storage: 50Gi         # Large for diffusion models

# GPU Resource Limits
resources:
  limits:
    amd.com/gpu: 1        # COMMENTED OUT

# Image
image: yanwk/comfyui-boot:rocm
CLI_ARGS: "--listen 0.0.0.0 --port 8188"
```

**Integration with Open WebUI**:
```
Settings > Images > Image Generation Engine: ComfyUI
ComfyUI Base URL: http://comfyui.kubeai-system.svc.cluster.local:8188
```

### Discrepancies Found
| Issue | Location | Current | Expected | Impact |
|-------|----------|---------|----------|--------|
| **Deployment Status** | Comments in YAML | "UNCOMMENT when GPU is installed" | Auto-detection or separate guide | Requires manual steps |
| **Model Population** | Documentation | Manual SSH download | Automated image pull or init container | Operational burden |
| **Integration Docs** | Minimal | URL provided for WebUI | Full workflow examples | Users need guidance |

---

## 4. KUBEAI ENDPOINT USAGE

### Fragmentation Analysis
**KUBEAI_ENDPOINT** appears in multiple forms across codebase:

#### Location 1: .env.example (Line 762)
```bash
KUBEAI_ENDPOINT=http://localhost:8080
```
**Context**: Development default (Docker Compose single-host)  
**Issue**: Localhost unreachable from K3s pods

#### Location 2: .env.local (Line 78)
```bash
KUBEAI_ENDPOINT=https://kubeai.fluxibri.lan
```
**Context**: K3s production (Ingress-based)  
**Issue**: Different from example, machine-specific

#### Location 3: openwebui-config-seed.json (Line 6)
```json
"base_url": "http://kubeai.kubeai-system.svc.cluster.local/openai/v1"
```
**Context**: Declarative seed consumed by the Open WebUI Kustomize base  
**Issue**: Cluster-local URL is correct for pods, but overlays should eventually template it from `environments/<env>/values.yaml`

> Legacy note: `deploy/configs/open-webui-config.json` remains for docker-compose workflows but is no longer applied in K3s.

#### Location 4: docker-compose.yml (Line 200)
```yaml
OPENAI_API_BASE_URL: "http://api_server:8100/v1"
```
**Context**: Phase 1 integration (direct to API server)  
**Issue**: Bypasses KubeAI Gateway

#### Location 5: Ingress Rules
```yaml
# ingress-kubeai.yaml - Backend service: kubeai, port 80
# ingress-openwebui.yaml - References kubeai.fluxibri.lan
```
**Context**: Traefik routing rules  
**Issue**: Hard dependency on ingress

### Service Discovery Mechanism
```
kubeai.fluxibri.lan
  ↓ (DNS resolution via CoreDNS)
kubeai-system namespace
  ↓ (Traefik ingress routing)
KubeAI Service (port 80)
  ↓
KubeAI gateway pods
```

### References in Code
```bash
# Environment usage locations
grep -r "KUBEAI_ENDPOINT" /home/codeai/fluxibri_core --include="*.md" --include="*.yaml" --include="*.json"

Results:
- INFRASTRUCTURE_AUDIT_2025_11_09.md (TODO item)
- NEXT_STEPS_AFTER_HARDWARE_DISCOVERY.md (Example curl)
- .env.example (Line 762)
- .env.local (Line 78)
- deploy/k3s/kubeai-values-open-webui-enhanced.yaml (commented)
```

### Discrepancies Found
| Issue | Impact | Recommendation |
|-------|--------|-----------------|
| **Endpoint URL Inconsistency** | Multiple endpoints for same service | Document canonical endpoint, use environment variables consistently |
| **Environment Variable Unused** | KUBEAI_ENDPOINT not read by apps | Implement env var injection in Helm charts |
| **Docker Compose Bypass** | Direct API server usage skips gateway | Use kubeai endpoint when available |
| **Hardcoded Domains** | Dependency on DNS resolution | Implement fallback to IP-based access |

---

docker-compose: Environment variables
## FOCUSED SUMMARY (KubeAI + Open WebUI + n8n + ComfyUI)

### Current State
| Service | Deployment Assets | Status |
|---------|-------------------|--------|
| **KubeAI Gateway & Models** | `deploy/k3s/kubeai-*`, `ingress-kubeai.yaml` | ✅ Running gateway with eight models; endpoint consumed by all clients. |
| **Open WebUI** | `deploy/k3s/bases/openwebui/*`, ingress, config seed | ✅ Production-ready via Kustomize base + overlays; legacy Compose JSON retained only for dev use. |
| **n8n Automation** | `deploy/k3s/n8n.yaml`, `docs/how-to/n8n_*.md` | ✅ Manifest complete with PostgreSQL + ingress; end-to-end webhook ↔️ KubeAI flow still pending validation. |
| **ComfyUI** | `deploy/k3s/comfyui-gpu.yaml`, sample workflow | ⚠️ Template ready; deployment awaits GPU node enablement + model sync. |

### Remaining Gaps (Only items that affect the four services)
1. **KUBEAI Endpoint Consistency** – Open WebUI seeds, n8n workflows, and ComfyUI docs each reference distinct gateway URLs (cluster-local, ingress, and direct API server). We need a single documented source of truth with environment overrides.
2. **n8n Local Testing Story** – There is no docker-compose profile for n8n, making it harder to exercise automations outside the cluster.
3. **ComfyUI Enablement** – The manifest still expects manual edits (uncomment GPU selectors, pre-stage models). Provide an activation checklist so it can be brought online without spelunking comments.
4. **Session Contract Adoption Proof** – While documented, we still need a verification note that each service emits/consumes the ULID session ID per the API reference (logs or curl traces).

### Targeted Recommendations
1. **Document + Template `KUBEAI_ENDPOINT`**
  - Surface the canonical endpoint in `.env`/`.env.example` and reference it from Open WebUI seed JSON, n8n workflow examples, and ComfyUI instructions.
  - Add a short helper snippet (even a `yq`/`envsubst` example) so operators don’t edit JSON by hand.

2. **Author a Minimal n8n Compose Profile**
  - Clone the K3s settings (basic auth, Postgres) into `deploy/compose` so webhooks → KubeAI flows can be rehearsed on laptops before promoting to K3s.

3. **Publish the ComfyUI Bring-up Checklist**
  - Spell out: enable GPU node selector, pull ROCm image, sync SDXL models, set `ComfyUI Base URL` inside Open WebUI. Include a verification curl.

4. **Session Contract Validation Note**
  - Capture a short test log per service demonstrating session propagation (Open WebUI conversation export, n8n execution log, ComfyUI `extra_pnginfo`). This keeps the inventory focused on the shared requirement binding the four services together.

---

**Report generated**: 2025-11-09  
**Updated**: 2025-11-17 (trimmed to KubeAI/Open WebUI/n8n/ComfyUI scope)
