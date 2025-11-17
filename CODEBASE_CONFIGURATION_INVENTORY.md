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

## 5. HARDCODED LOCALHOST & IP ADDRESSES

### Localhost:5000 Registry Issues

**Location**: /home/codeai/fluxibri_core/.env.local (Line 12)
```bash
REGISTRY=localhost:5000
```
**Problem**: In multi-node K3s, localhost unreachable from worker nodes  
**Should be**: `192.168.1.13:5000` (Coordinator IP)  
**Status**: ✅ Documented in INFRASTRUCTURE_AUDIT_2025_11_09.md as Priority 1

### Hardcoded Service Names (Docker Compose)
| Variable | Value | Scope | Issue |
|----------|-------|-------|-------|
| `REDIS_HOST` | redis (service name) | Container-to-container | ✅ Correct |
| `ORCHESTRATOR_HOST` | orchestrator | Container-to-container | ✅ Correct |
| `OLLAMA_URL` | http://ollama:11434 | Container-to-container | ✅ Correct |
| `SEARXNG_ENDPOINT` | http://searxng:8080/search | Documented | ⚠️ HTTP only |
| `EMBED_GRPC_ADDR` | embed_server:8125 | Documented | ✅ Correct |

### Hardcoded K3s Service Names

**Location**: /home/codeai/fluxibri_core/.env.example (Lines 279-306)
```bash
LLMD_GATEWAY_HOST=fluxibri-gateway.fluxibri.svc.cluster.local
LLMD_MICRO_ENDPOINT=http://fluxibri-gateway.fluxibri.svc.cluster.local:8000/llmd/micro
LLMD_SMALL_ENDPOINT=http://fluxibri-gateway.fluxibri.svc.cluster.local:8000/llmd/small
LLMD_BIG_ENDPOINT=http://fluxibri-gateway.fluxibri.svc.cluster.local:8000/llmd/big
```
**Status**: ✅ Correct FQDN pattern for K3s

### IP Address References

**Fixed IPs in Use**:
- `192.168.1.13` - K3s Coordinator (Raspberry Pi 5)
- `192.168.1.215` - Worker Node (Laptop)
- `192.168.1.1` - Router (implicit gateway)

**Documented Legacy IPs (Archived)**:
- `192.168.2.x` - Old network range (50+ references in archived docs)

**Localhost Bindings**:
- `127.0.0.1` - NODE_IP in .env (line 896)
- `localhost:9000` - ORCHESTRATOR_ADDR in .env
- `localhost:6379` - REDIS_HOST in .env

### Discrepancies Found
| Issue | Current | Expected | Priority |
|-------|---------|----------|----------|
| **Multi-node Registry** | localhost:5000 | 192.168.1.13:5000 | 🔴 HIGH |
| **NODE_IP Hardcode** | 127.0.0.1 | Auto-detect or override | 🟡 MEDIUM |
| **Docker Compose Localhost** | localhost:9000 | Works locally, documented | ✅ OK |

---

## 6. DISCREPANCIES: .ENV DOCUMENTATION VS IMPLEMENTATION

### Comparison Matrix

| Variable | .env.example | .env | .env.local | docker-compose.yml | Actual Use |
|----------|---|---|---|---|---|
| **REGISTRY** | localhost:5000 | localhost:5000 | 192.168.1.13:5000 | - | Both (dev/prod) |
| **KUBEAI_ENDPOINT** | http://localhost:8080 | Not set | https://kubeai.fluxibri.lan | - | Multiple values |
| **OPENAI_API_BASE_URL** | Not documented | Not set | Not set | http://api_server:8100/v1 | docker-compose only |
| **SEARXNG_ENDPOINT** | http://searxng:8080/search | http://searxng:8080/search | Not set | Inherited from .env | Container use |
| **N8N_BASIC_AUTH_PASSWORD** | Commented | Commented | Plain text | - | K3s secret |
| **DATABASE_URL** | sqlite:////app/backend/data/webui.db | sqlite://... | Not set | Inherited | SQLite path |

### Major Inconsistencies

#### 1. API Backend Fragmentation
```
.env.example:
  VLLM_ENDPOINT=http://localhost:8000/v1       # Direct vLLM
  
docker-compose.yml:
  OPENAI_API_BASE_URL=http://api_server:8100/v1  # Direct API server
  
.env.local (K3s):
  KUBEAI_ENDPOINT=https://kubeai.fluxibri.lan   # Via gateway

Resolution:
  - Docker Compose: Uses Phase 1 integration (API server directly)
  - K3s: Uses KubeAI gateway with ingress
  - Status: DOCUMENTED but not unified
```

#### 2. Security Credential Storage
```
.env:          Passwords commented out
.env.local:    Passwords in plain text
K3s manifests: Kubernetes secrets
docker-compose: Environment variables

Issue: Multiple storage mechanisms, hard to audit
```

#### 3. SearxNG Endpoint Evolution
```
Old: http://localhost:8888/search               (Docker host binding)
Current: http://searxng:8080/search             (Docker service name)
K3s: https://searxng.fluxibri.lan/search        (Ingress HTTPS)

Status: PARTIALLY DOCUMENTED
```

---

## SUMMARY TABLE: What Exists

### ✅ FULLY IMPLEMENTED
| Component | Location | Status | Integration |
|-----------|----------|--------|-------------|
| **Open WebUI** | deploy/k3s/bases/openwebui/* | ✅ Complete | Base + overlays manage config seed + PVC |
| **n8n** | deploy/k3s/n8n.yaml | ✅ Complete manifest | PostgreSQL, ingress ready |
| **KubeAI** | ingress-kubeai.yaml | ✅ Ingress deployed | 8 models, autoscaling |
| **Docker Compose** | deploy/compose/docker-compose.yml | ✅ Fully configured | Ollama, Redis, searxng |
| **Environment Hierarchy** | .env, .env.local, docker-compose | ✅ 3-tier system | Working as designed |

### ⚠️ PARTIALLY IMPLEMENTED
| Component | Location | Status | Gap |
|-----------|----------|--------|-----|
| **ComfyUI** | deploy/k3s/comfyui-gpu.yaml | ✅ Template | Not deployed (GPU required) |
| **KubeAI Endpoint** | Multiple files | ✅ Defined | Fragmented, not unified |
| **n8n Integration** | docs/how-to/n8n_*.md | ✅ Documented | Not tested end-to-end |
| **Open WebUI Config** | openwebui-config-seed.json + overlays | ✅ Kustomize-first | Legacy JSON retained for Compose |

### ❌ MISSING/INCOMPLETE
| Component | Expected | Current | Impact |
|-----------|----------|---------|--------|
| **Docker Compose n8n** | Should exist | Missing | Can't test locally |
| **Unified API Endpoint** | Single KUBEAI_ENDPOINT var | Multiple endpoints | Confusion |
| **Multi-node Registry Fix** | 192.168.1.13:5000 | localhost:5000 in .env.local | Breaks multi-node |
| **ComfyUI Integration Guide** | Step-by-step | Minimal docs | Users need help |
| **Helm Values** | Production-ready | Partial | IaC incomplete |

---

## RECOMMENDATIONS

### PRIORITY 1: CRITICAL (Do First)
1. **Fix Multi-node Registry** (5 min)
   - Update .env.local: `REGISTRY=192.168.1.13:5000`
   - Document in git commit

2. **Unify KUBEAI_ENDPOINT** (30 min)
  - Create single source of truth in .env
  - Template `deploy/k3s/bases/openwebui/openwebui-config-seed.json` from that value (legacy `open-webui-config.json` only for Compose)
  - Document in ARCHITECTURE.md

3. **Add Docker Compose n8n** (20 min)
   - Copy n8n.yaml to docker-compose format
   - Test locally with docker-compose up -d n8n

### PRIORITY 2: HIGH (This Week)
4. **Unify API Endpoint Configuration** (1 hour)
   - Consolidate: VLLM_ENDPOINT, OPENAI_API_BASE_URL, KUBEAI_ENDPOINT
   - Document routing: Direct vs Gateway vs Ingress

5. **Add ComfyUI Integration Tests** (2 hours)
   - Create test workflow JSON
   - Document Open WebUI integration steps

6. **Create Production Helm Charts** (4 hours)
   - Extract values into separate files
   - Support multiple environments (dev/prod/staging)

### PRIORITY 3: MEDIUM (Next 2 Weeks)
7. **Security: Secrets Management** (2 hours)
   - Move .env.local credentials to secret management
   - Document in security guide

8. **Complete IaC Documentation** (3 hours)
   - Architecture decision record for each service
   - Deployment checklist

9. **End-to-End Testing** (4 hours)
   - Test all integration points
   - Create deployment validation script

---

## FILE INVENTORY

### Core Configuration Files (by size)
```
-rw-rw-r--  66KB    .env                          (Production defaults)
-rw-rw-r--  66KB    .env.example                  (Template)
-rw-rw-r--  2.7KB   .env.local                    (Machine overrides - gitignored)
-rw-rw-r--  2KB     deploy/k3s/bases/openwebui/openwebui-config-seed.json   (Kustomize seed)
-rw-rw-r--  2KB     deploy/configs/open-webui-config.json                   (Legacy Compose template)
-rw-rw-r--  20KB    deploy/k3s/kubeai-models-optimized.yaml
-rw-rw-r--  15KB    deploy/k3s/ingress-services-consolidated.yaml
```

### Service Deployment Files
```
/deploy/k3s/
  ├── n8n.yaml                          (PostgreSQL + n8n + Ingress)
  ├── comfyui-gpu.yaml                  (ROCm-enabled, not deployed)
  ├── ingress-openwebui.yaml            (Open WebUI ingress)
  ├── ingress-kubeai.yaml               (KubeAI gateway ingress)
  ├── ingress-searxng.yaml              (SearxNG ingress)
  └── kubeai-*.yaml                     (6 model configuration files)

/deploy/compose/
  ├── docker-compose.yml                (Main orchestration)
  ├── docker-compose.minimal.yml        (Lightweight)
  └── Profiles: single, gpu, embedding
```

---

**Report generated**: 2025-11-09  
**Analyst**: AI Assistant  
**Recommendations Priority**: 1 > 2 > 3 (by urgency)
