---
title: "Service Deployment Quickstarts"
summary: "Concise setup guides for major services: SearXNG, Open WebUI, and ComfyUI"
updated: 2026-01-23
---

# Service Deployment Quickstarts

This guide provides streamlined instructions for deploying and configuring core services on the Fluxibri cluster.

## 🔍 SearXNG


## Overview

This guide gets you up and running with SearxNG + Open WebUI intelligent search in under 10 minutes.

## Prerequisites

- Docker and Docker Compose installed
- 4GB+ RAM available
- Ports 8888 (SearxNG) and 3000 (Open WebUI) available

## Quick Start

### 1. Start Services

```bash
cd /home/codeai/fluxibri_core/deploy/compose

# Start SearxNG
docker compose up -d searxng

# Verify SearxNG is running
curl "http://localhost:8888/search?q=test&format=json"
```

You should see JSON output with search results.

### 2. Start Open WebUI

```bash
# Start Open WebUI with optimized configuration
docker compose up -d open-webui

# Check logs
docker compose logs -f open-webui
```

Wait for the message: "Application startup complete"

### 3. Configure Open WebUI

1. **Open Browser**: Navigate to http://localhost:3000

2. **Create Admin Account**:
   - Email: your@email.com
   - Password: (choose a secure password)

3. **Enable Web Search**:
   - Click your profile → Admin Panel
   - Navigate to Settings → Documents
   - Scroll to "Web Search"
   - Verify these settings:
     - ✅ Enable Web Search
     - Engine: `searxng`
     - SearxNG URL: `http://searxng:8080`
     - Result Count: `10`

4. **Configure Context Length** (CRITICAL):
   - Admin Panel → Models
   - Find your default model (e.g., `llmd-big`)
   - Click gear icon → Advanced Parameters
   - Set "Context Length" to `16384` or higher
   - Click Save

### 4. Test Web Search

Create a new chat and enable web search:

1. **Click the chat input box**
2. **Click the "+" button** → Enable "Web Search"
3. **Try a query**:
   ```
   What are the latest features in Kubernetes 1.30?
   ```

You should see:
- 🔍 "Searching the web..." indicator
- Search results being retrieved
- Answer with inline citations [Source: ...]

### 5. Verify Intelligent Search

Test different query types to see intelligent routing:

**Technical Query**:
```
How to fix "connection refused" error in Docker?
```
Should prioritize Stack Overflow and GitHub results.

**Academic Query**:
```
Latest research on transformer attention mechanisms
```
Should use Google Scholar and arXiv.

**News Query**:
```
Latest Kubernetes release announcement
```
Should use news engines with recent results.

**Code Query**:
```
Golang context cancellation example
```
Should prioritize GitHub and code repositories.

## Verification

### Check SearxNG Engines

```bash
# Test different categories
curl "http://localhost:8888/search?q=kubernetes&format=json&categories=it"
curl "http://localhost:8888/search?q=machine+learning&format=json&categories=science"
```

### Check Logs

```bash
# SearxNG logs
docker compose logs searxng | tail -20

# Open WebUI logs
docker compose logs open-webui | tail -20

# Orchestrator logs (if using Fluxibri orchestrator)
docker compose logs orchestrator | grep "INTELLIGENT_SEARCH"
```

### Check Metrics (Optional)

If monitoring is enabled:

```bash
# Start Prometheus and Grafana
docker compose --profile monitoring up -d

# Access Grafana
open http://localhost:3001
# Default: admin/admin

# Import dashboard: deploy/dashboards/intelligent_search.json
```

## Troubleshooting

### Web Search Not Working

**Symptom**: No search results appear

**Check 1**: SearxNG is accessible
```bash
curl http://localhost:8888/search?q=test&format=json
```

If this fails:
```bash
docker compose logs searxng
docker compose restart searxng
```

**Check 2**: JSON format enabled
```bash
# Should see "json" in formats list
docker compose exec searxng cat /etc/searxng/settings.yml | grep -A 3 "formats:"
```

If missing:
```bash
docker compose down searxng
docker compose up -d searxng
```

**Check 3**: Open WebUI configuration
```bash
docker compose exec open-webui env | grep SEARX
```

Should show:
```
ENABLE_RAG_WEB_SEARCH=true
RAG_WEB_SEARCH_ENGINE=searxng
SEARXNG_QUERY_URL=http://searxng:8080/search?q=<query>&format=json
```

### Poor Result Quality

**Solution 1**: Increase result count
```bash
# Edit docker-compose.yml
# Change: RAG_WEB_SEARCH_RESULT_COUNT: "10"
# To: RAG_WEB_SEARCH_RESULT_COUNT: "15"

docker compose up -d open-webui
```

**Solution 2**: Enable hybrid search
```bash
# Edit docker-compose.yml
# Add: ENABLE_RAG_HYBRID_SEARCH: "true"

docker compose up -d open-webui
```

**Solution 3**: Increase context length
- Admin Panel → Models → Advanced Parameters
- Set Context Length to 32768 (if you have enough RAM)

### Slow Search

**Solution 1**: Enable parallel requests
```bash
# Edit docker-compose.yml
# Ensure: RAG_WEB_SEARCH_CONCURRENT_REQUESTS: "10"
```

**Solution 2**: Reduce enabled engines
```bash
# Edit deploy/compose/searxng/settings.yml
# Remove slow engines from keep_only list
```

**Solution 3**: Adjust timeouts
```bash
# Edit deploy/compose/searxng/settings.yml
outgoing:
  request_timeout: 2.0  # Faster timeout
  max_request_timeout: 10.0
```

## Configuration

### Environment Variables (.env)

Create/edit `.env` file in deploy/compose/:

```bash
# SearxNG
SEARXNG_IMAGE=searxng/searxng:latest
SEARXNG_HOST_PORT=8888
SEARXNG_BASE_URL=http://localhost:8888

# Open WebUI
OPEN_WEBUI_IMAGE=ghcr.io/open-webui/open-webui:main
OPEN_WEBUI_PORT=3000

# RAG Configuration
ENABLE_RAG_WEB_SEARCH=true
RAG_WEB_SEARCH_ENGINE=searxng
RAG_WEB_SEARCH_RESULT_COUNT=10
RAG_WEB_SEARCH_CONCURRENT_REQUESTS=10
SEARXNG_QUERY_URL=http://searxng:8080/search?q=<query>&format=json

# Ollama Context
OLLAMA_NUM_CTX=16384

# RAG Settings
CHUNK_SIZE=500
CHUNK_OVERLAP=100
ENABLE_RAG_HYBRID_SEARCH=true
RAG_TOP_K=5
```

### SearxNG Engine Selection

Edit `deploy/compose/searxng/settings.yml`:

```yaml
use_default_settings:
  engines:
    keep_only:
      # For developers
      - google
      - stackoverflow
      - github
      - npm
      - pypi

      # For researchers
      - google scholar
      - arxiv
      - pubmed

      # General
      - wikipedia
      - duckduckgo
```

## Performance Tips

### For Limited RAM (4-8GB)

```yaml
# docker-compose.yml
services:
  open-webui:
    environment:
      OLLAMA_NUM_CTX: "8192"  # Reduce context
      RAG_WEB_SEARCH_RESULT_COUNT: "5"  # Fewer results
      CHUNK_SIZE: "400"  # Smaller chunks
```

### For Better Quality (16GB+)

```yaml
services:
  open-webui:
    environment:
      OLLAMA_NUM_CTX: "32768"  # Large context
      RAG_WEB_SEARCH_RESULT_COUNT: "15"  # More results
      CHUNK_SIZE: "800"  # Larger chunks
      ENABLE_RAG_HYBRID_SEARCH: "true"  # Better retrieval
```

### For Speed

```yaml
services:
  open-webui:
    environment:
      RAG_WEB_SEARCH_CONCURRENT_REQUESTS: "15"  # More parallel
      CHUNK_SIZE: "300"  # Smaller chunks = faster
```

## Next Steps

1. **Read Full Documentation**: `docs/2_how-to/Intelligent_Search_Integration_Guide.md`

2. **Optimize System Prompts**: See `deploy/configs/system_prompts_rag.md`

3. **Setup Monitoring**: Enable Prometheus and Grafana
   ```bash
   docker compose --profile monitoring up -d
   ```

4. **Production Deployment**: See Kubernetes guides in `docs/2_how-to/deploy/`

5. **Customize Classification**: Edit `pkg/webresearch/intelligent/query_classifier.go`

## Support

- **Documentation**: `docs/2_how-to/`
- **Issues**: GitHub Issues
- **Logs**: `docker compose logs -f`

## Quick Reference

### Useful Commands

```bash
# Restart SearxNG
docker compose restart searxng

# View SearxNG settings
docker compose exec searxng cat /etc/searxng/settings.yml

# Test search
curl "http://localhost:8888/search?q=test&format=json" | jq '.results | length'

# Check Open WebUI env
docker compose exec open-webui env | grep -E "(SEARX|RAG|OLLAMA)"

# Follow logs
docker compose logs -f searxng open-webui

# Check resource usage
docker stats

# Update images
docker compose pull
docker compose up -d
```

### Port Reference

| Service    | Port  | URL                    |
| ---------- | ----- | ---------------------- |
| SearxNG    | 8888  | http://localhost:8888  |
| Open WebUI | 3000  | http://localhost:3000  |
| Ollama     | 11434 | http://localhost:11434 |
| Prometheus | 9090  | http://localhost:9090  |
| Grafana    | 3001  | http://localhost:3001  |

---

Last Updated: 2025-11-04

---

## 🌐 Open WebUI


**Audience:** Developers and power users running Fluxibri locally (no
TLS, no reverse proxy)

**Goal:** Get Open WebUI running with Fluxibri's **llama-box** gateway in 5
minutes with secure defaults (no TLS, local-only).

------------------------------------------------------------------------

## Quick Start (TL;DR)

``` bash
# 1. Generate secure key
openssl rand -base64 32 > .webui_secret

# 2. Add to .env.local
cat >> .env.local <<EOF
WEBUI_SECRET_KEY=$(cat .webui_secret)
DEFAULT_USER_ROLE=user
ENABLE_ADMIN_CHAT_ACCESS=false
EOF

# 3. Start stack
./fluxibri up --quick

# 4. Open browser: http://localhost:3000
# 5. Create first admin account (auto-admin)
# 6. Configure via admin panel: http://localhost:3000/admin
```

------------------------------------------------------------------------

## Understanding PersistentConfig (CRITICAL)

Open WebUI uses a **PersistentConfig** system where certain environment
variables are:

-   ✅ **Loaded on first launch** from `.env` / `.env.local`
-   ❌ **Ignored on subsequent launches** (values stored in database)

**PersistentConfig Variables** (incomplete list): - `ENABLE_SIGNUP` -
`DEFAULT_USER_ROLE` - `WEBUI_URL` - `ENABLE_LOGIN_FORM` - Most UI and
feature toggles

### How to Update After First Launch

**Option 1: Admin Panel** (Recommended): - Navigate to
http://localhost:3000/admin - Change settings via UI - Changes persist
immediately (no restart needed)

**Option 2: Force ENV Reload**:

``` bash
# Add to .env.local
ENABLE_PERSISTENT_CONFIG=false

# Restart stack
./fluxibri down && ./fluxibri up --quick
```

**Option 3: Fresh Install** (Nuclear):

``` bash
# ⚠️ WARNING: Deletes all users, chats, and settings!
docker volume rm compose_open_webui_data
./fluxibri up --quick
```

### Best Practice

**Set all environment variables BEFORE first `docker compose up`**

This ensures your desired configuration is locked in on first launch.

------------------------------------------------------------------------

## Initial Setup Workflow

### Step 1: Configure Environment

**Minimum Required (in `.env.local`):**

``` bash
# Security (REQUIRED - generate with: openssl rand -base64 32)
WEBUI_SECRET_KEY=<your-secure-key-here>

# User Management (Recommended for local)
DEFAULT_USER_ROLE=user              # Auto-activate users (not "pending")
ENABLE_ADMIN_CHAT_ACCESS=false      # Privacy-first (admins don't see other chats)
```

**Optional Security Hardening:**

``` bash
# Disable external sharing
ENABLE_COMMUNITY_SHARING=false

# Enforce model access control
BYPASS_MODEL_ACCESS_CONTROL=false
```

### Step 2: Start Stack

``` bash
./fluxibri up --quick
```

**Expected output:**

    ✓ Redis ready
    ✓ Orchestrator ready
    ✓ Retriever ready
    ✓ Workers registered (3/3)
    ✓ Open WebUI ready (http://localhost:3000)

### Step 3: Create First Admin Account

1.  **Open browser:** http://localhost:3000
2.  **You'll see:** Welcome/signup page
3.  **Click:** "Sign up"
4.  **Enter:**
    - Name: Your name
    - Email: your@email.com
    - Password: (strong password)
5.  **Submit:** Account created

**IMPORTANT:** This first account automatically becomes **admin**
(regardless of `DEFAULT_USER_ROLE` setting)

### Step 4: Signup Auto-Disables (Security Feature)

After first registration, `ENABLE_SIGNUP` automatically becomes `false`.

**Why?** Prevents unauthorized user registration on your local instance.

**To add more users:**

**Option 1: Admin Panel** (Recommended):

    http://localhost:3000/admin/users → "Add User"

**Option 2: Re-enable Signup** (Temporary):

    http://localhost:3000/admin → Toggle "Enable New Sign Ups" → ON

(Friends can now self-register, then disable again)

### Step 5: Configure Admin Panel

Navigate to http://localhost:3000/admin

**Available Settings (No Restart Required):**

-   ✅ Enable/disable signup
-   ✅ Change default user role
-   ✅ Configure API keys
-   ✅ Set user permissions
-   ✅ Manage OAuth/LDAP
-   ✅ RAG settings
-   ✅ Model defaults

**Settings Requiring Restart:**

-   ❌ `WEBUI_SECRET_KEY` (not PersistentConfig)
-   ❌ `DATABASE_URL` (structural)
-   ❌ Resource limits
-   ❌ Port mappings

------------------------------------------------------------------------

## User Permissions Configuration (Advanced)

Open WebUI provides granular control over user capabilities.

### Permission Categories

**Workspace Permissions** (shared resources):

``` bash
# In .env.local (BEFORE first launch)
USER_PERMISSIONS_WORKSPACE_MODELS_ACCESS=false      # Users can't add models
USER_PERMISSIONS_WORKSPACE_KNOWLEDGE_ACCESS=false   # Users can't add knowledge bases
USER_PERMISSIONS_WORKSPACE_PROMPTS_ACCESS=false     # Users can't add prompts
USER_PERMISSIONS_WORKSPACE_TOOLS_ACCESS=false       # Users can't add tools
```

**Chat Permissions** (interface features):

``` bash
USER_PERMISSIONS_CHAT_FILE_UPLOAD=true              # Allow file uploads
USER_PERMISSIONS_CHAT_DELETE=true                   # Allow chat deletion
USER_PERMISSIONS_CHAT_EDIT=true                     # Allow message editing
USER_PERMISSIONS_CHAT_TEMPORARY=true                # Allow temporary chats
```

**Feature Permissions** (external integrations):

``` bash
USER_PERMISSIONS_FEATURES_WEB_SEARCH=true           # Allow web search
USER_PERMISSIONS_FEATURES_IMAGE_GENERATION=true     # Allow image generation
USER_PERMISSIONS_FEATURES_CODE_INTERPRETER=true     # Allow code execution
```

### Managing via Admin Panel

**Per-User Permissions:**

    http://localhost:3000/admin/users → Select user → Edit permissions

**Group-Based Permissions:**

    http://localhost:3000/admin/groups → Create group → Set permissions

### Example: Restrict File Uploads

**Before First Launch:**

``` bash
# .env.local
USER_PERMISSIONS_CHAT_FILE_UPLOAD=false
```

**After First Launch:**

    Admin Panel → Settings → User Permissions → Chat → File Upload → OFF

------------------------------------------------------------------------

## Security Best Practices

### ✅ DO

1.  **Generate secure `WEBUI_SECRET_KEY`**

    ``` bash
    openssl rand -base64 32
    ```

2.  **Set `DEFAULT_USER_ROLE=user`** (for local convenience)

---

## TLS & Automated Config Seeding (Local & Staging)

Open WebUI is primarily a web application and all production-grade deployments should use TLS via `cert-manager` and proper Ingress configuration. For local and staging environments we provide an idempotent approach to generate certs and seed the Open WebUI configuration.

### Local TLS (Self-signed, idempotent)

1. Generate a local CA and certificates for the Open WebUI hosts. This is idempotent and safe to re-run:

```bash
scripts/ops/generate_local_certs.sh --hosts "openwebui.fluxibri.lan,open-webui.llama-box-system.svc.cluster.local,open-webui" --name openwebui
```

2. The script creates and applies a Kubernetes TLS secret `openwebui-tls` (namespace: `llama-box-system`). The Open WebUI `Deployment` mounts this secret into `/certs` and automatically sets `TLS_CERT` and `TLS_KEY` env variables if those files exist.

3. To make the local CA trusted on your machine follow the multi-node setup distribution steps in `docs/2_how-to/deploy/Multinode_RPi5_Setup_Guide.md`.

### Production TLS

1. Install cert-manager and create a `ClusterIssuer` for `letsencrypt-prod`.
2. Add `cert-manager.io/cluster-issuer: "letsencrypt-prod"` annotations to the Ingress resources and ensure `tls.secretName` is set to `fluxibri-wildcard-tls`.

### Seed Open WebUI configuration (idempotent)

The Open WebUI `webui.db` persists the configuration and many settings are ignored after initial startup. To keep everything consistent and idempotent in infra-as-code, we provide a seeding job that merges a JSON file into `webui.db` safely.

1. Edit `deploy/k3s/bases/openwebui/openwebui-config-seed.json` to include the default UI settings and models you want pre-registered (for example `raptor-mini`). This file is now wired directly into the Open WebUI Kustomize base so normal overlay applies automatically generate the ConfigMaps and Job.
2. Run the wrapper script if you need to trigger the Job manually (for example, to force a reseed without redeploying the overlay):

```bash
scripts/ops/seed_openwebui_config.sh deploy/k3s/bases/openwebui/openwebui-config-seed.json
```

3. The job merges UI settings and model records into the database in an idempotent way and can be re-run whenever you need to add new defaults.


    - Auto-activates users without manual approval
    - Still secure (first user gets admin)

3.  **Disable admin chat access** (`ENABLE_ADMIN_CHAT_ACCESS=false`)

    - Privacy-first approach
    - Admins only see their own chats

4.  **Disable community sharing** (`ENABLE_COMMUNITY_SHARING=false`)

    - Prevents external data leaks

5.  **Keep signup disabled after first user** (default behavior)

    - Add users via admin panel

### ❌ DON'T

1.  **Don't use default secret key**
    (`change-this-secret-key-in-production`)
    - Insecure sessions, predictable tokens
2.  **Don't set `ENABLE_LOGIN_FORM=false` without OAuth**
    - Results in inability to login!
    - Only disable if `ENABLE_OAUTH_SIGNUP=true`
3.  **Don't change PersistentConfig ENV after first launch**
    - Values ignored (use admin panel instead)
4.  **Don't bypass model access control** (unless intentional)
    - `BYPASS_MODEL_ACCESS_CONTROL=false` maintains security

------------------------------------------------------------------------

## Troubleshooting

### Issue: "Cannot log in after first setup"

**Symptom:** Login form missing or credentials rejected

**Causes:** 1. `ENABLE_LOGIN_FORM=false` without OAuth 2. Wrong
`WEBUI_SECRET_KEY` (changed after sessions created) 3. Database
corruption

**Fix:**

``` bash
# Check login form enabled
docker exec compose-open-webui-1 env | grep ENABLE_LOGIN_FORM
# Should output: ENABLE_LOGIN_FORM=true

# If false, use admin panel or reset:
docker volume rm compose_open_webui_data  # ⚠️ Loses all data!
./fluxibri up --quick
```

### Issue: "Signup disabled, can't create second account"

**Symptom:** Signup button grayed out or missing

**Cause:** Auto-disable after first user (security feature)

**Fix (Temporary):**

    Admin Panel → Settings → Enable New Sign Ups → ON
    (Register users, then disable again)

**Fix (Permanent):**

``` bash
# .env.local
ENABLE_PERSISTENT_CONFIG=false
ENABLE_SIGNUP=true

# Restart
./fluxibri down && ./fluxibri up --quick
```

### Issue: "New users stuck in 'pending' status"

**Symptom:** Users register but can't access UI

**Cause:** `DEFAULT_USER_ROLE=pending` (requires manual admin approval)

**Fix (Before First Launch):**

``` bash
# .env.local
DEFAULT_USER_ROLE=user  # Auto-activate
```

**Fix (After First Launch):**

    Admin Panel → Users → Select user → Change role to "user" → Save

### Issue: "Environment variable changes not applied"

**Symptom:** Changed ENV but UI still shows old values

**Cause:** PersistentConfig system (ENV only loads on first launch)

**Fix:**

    Admin Panel → Change settings via UI (recommended)
    OR
    .env.local → ENABLE_PERSISTENT_CONFIG=false → Restart

### Issue: "Admin can't see user chats (Privacy concern)"

**Symptom:** Want to disable admin chat access

**Cause:** Default `ENABLE_ADMIN_CHAT_ACCESS=true`

**Fix:**

``` bash
# .env.local (BEFORE first launch)
ENABLE_ADMIN_CHAT_ACCESS=false

# After first launch:
Admin Panel → Settings → Privacy → Admin Chat Access → OFF
```

------------------------------------------------------------------------

## Phase 2/3 Preview: OAuth/SSO

**Not included in Phase 1** (local setup without TLS).

**Required for OAuth:**

``` bash
# Phase 2+ configuration
WEBUI_URL=https://your-domain.com  # Public URL
ENABLE_OAUTH_SIGNUP=true
OAUTH_CLIENT_ID=<your-client-id>
OAUTH_CLIENT_SECRET=<your-secret>
OAUTH_PROVIDER_NAME=google  # google|github|oidc|etc.
```

**Reference:** Open WebUI OAuth documentation
(https://docs.openwebui.com/tutorials/integrations/oauth)

------------------------------------------------------------------------

## Summary: Phase 1 Configuration Checklist

### Before First Launch

-   [ ] Generate secure `WEBUI_SECRET_KEY` (`openssl rand -base64 32`)
-   [ ] Set `DEFAULT_USER_ROLE=user` (auto-activate users)
-   [ ] Set `ENABLE_ADMIN_CHAT_ACCESS=false` (privacy-first)
-   [ ] Optional: `ENABLE_COMMUNITY_SHARING=false` (no external sharing)
-   [ ] Start stack: `./fluxibri up --quick`

### During First Launch

-   [ ] Access http://localhost:3000
-   [ ] Create first admin account (auto-admin)
-   [ ] Verify signup auto-disabled

### After First Launch

-   [ ] Configure admin panel (http://localhost:3000/admin)
-   [ ] Add additional users (if needed)
-   [ ] Set user permissions
-   [ ] Test llama-box integration (`llmd-micro`, `llmd-small`, `llmd-big`
    models via `/v1/models` or admin panel)

### Validation

-   [ ] All users can log in
-   [ ] Chat interface works
-   [ ] Models respond (llama-box tiers)
-   [ ] Admin panel accessible
-   [ ] No security warnings

------------------------------------------------------------------------

## References

-   **Open WebUI Documentation:** https://docs.openwebui.com
-   **Environment Variables:**
    https://docs.openwebui.com/getting-started/env-configuration/
-   **Fluxibri Configuration:**
    `docs/2_how-to/deploy/OPEN_WEBUI_llama-box_Configuration.md` (canonical llama-box gateway setup)
-   **Docker Compose:** `deploy/compose/docker-compose.yml`
-   **Phase 1 Implementation:** `docs/7_archive/legacy/implementations/PHASE1_IMPLEMENTATION_ROADMAP.md`

------------------------------------------------------------------------

## Support

**Issues?** Check troubleshooting section first.

**Still stuck?** File an issue with: - Environment: `.env.local` (redact
secrets) - Logs: `docker logs compose-open-webui-1 --tail=50` - Browser
console errors (F12 → Console) - Expected vs actual behavior

---

## 🎨 ComfyUI


**Status**: 🟢 Production-Ready (GPU-required)
**Version**: 1.0 (2025-11-09)
**Audience**: DevOps, ML engineers, integration specialists
**Prerequisites**: NVIDIA GPU, 8GB+ VRAM, K3s cluster or Docker

---

## 🎯 Overview

ComfyUI is a **node-based visual interface for Stable Diffusion** image generation. This guide covers:

- ✅ Standalone Docker deployment (development)
- ✅ Kubernetes (K3s) deployment (production)
- ✅ Integration with Open WebUI (image generation)
- ✅ Integration with n8n (workflow automation)
- ✅ Model management and optimization
- ✅ GPU resource allocation

---

## 🏗️ Architecture

```
┌──────────────────────────┐
│    User Interface        │
│  Open WebUI / n8n        │
└────────────┬─────────────┘
             │ API Call
             │ POST /api/prompt
             ▼
┌──────────────────────────────┐
│     ComfyUI Server           │
│ (Node-based, REST API)       │
│                              │
├─ Queue Manager              │
├─ Execution Engine           │
├─ Model Manager              │
└─────────────┬────────────────┘
              │
              ▼
┌──────────────────────────────┐
│   NVIDIA GPU                 │
│  (Stable Diffusion)          │
│  (ControlNet, VAE, etc.)     │
└──────────────────────────────┘

API Endpoints:
  GET  /api/models             → List available models
  GET  /api/extensions         → List loaded extensions
  POST /api/prompt             → Queue inference task
  GET  /api/history/{prompt_id}→ Get result when complete
  GET  /api/system/status      → System health check
```

---

## 🚀 Docker Deployment (Development)

### Prerequisites

```bash
# Check NVIDIA GPU is available
nvidia-smi

# Required: NVIDIA Container Runtime
docker run --rm --runtime=nvidia nvidia/cuda:11.8.0-runtime-ubuntu22.04 nvidia-smi
```

### Manual Docker Run

```bash
# Download/clone ComfyUI
git clone https://github.com/comfyanonymous/ComfyUI.git
cd ComfyUI

# Install dependencies
pip install -r requirements.txt

# Run with GPU
python main.py --listen 0.0.0.0 --port 8188

# Access at: http://localhost:8188
```

### Docker Compose (Not Yet in fluxibri docker-compose.yml)

```yaml
# Add to deploy/compose/docker-compose.yml (future enhancement)
  comfyui:
    image: ghcr.io/comfyanonymous/comfyui:latest
    ports:
      - "${COMFYUI_PORT:-8188}:8188"
    environment:
      # GPU configuration
      NVIDIA_VISIBLE_DEVICES: all
      NVIDIA_DRIVER_CAPABILITIES: compute,utility
      # Model cache
      COMFYUI_MODELS_PATH: /models
    volumes:
      - ${MODEL_CACHE}/comfyui/models:/models:rw
      - ${MODEL_CACHE}/comfyui/outputs:/outputs:rw
    deploy:
      resources:
        reservations:
          devices:
            - driver: nvidia
              count: 1
              capabilities: [gpu]
    healthcheck:
      test: ["CMD-SHELL", "curl -sf http://localhost:8188/api/status || exit 1"]
      interval: 30s
      timeout: 10s
      retries: 3
```

---

## ☸️ Kubernetes (K3s) Deployment

### Manifests Already Available

```bash
# ComfyUI deployment template (K3s)
/home/codeai/fluxibri_core/deploy/k3s/comfyui-deployment.yaml
/home/codeai/fluxibri_core/deploy/k3s/comfyui-gpu.yaml
/home/codeai/fluxibri_core/deploy/k3s/comfyui-test-workflow.json
```

### Deployment Steps

**Step 1: Create ComfyUI Deployment**

```bash
# Apply the K3s manifest
kubectl apply -f deploy/k3s/comfyui-gpu.yaml

# Monitor startup (can take 2-5 minutes for model loading)
kubectl get pods -n default -l app=comfyui -w

# Check logs
kubectl logs -n default -l app=comfyui -f
```

**Step 2: Verify Deployment**

```bash
# Port-forward for testing
kubectl port-forward -n default svc/comfyui 8188:8188

# Test API
curl http://localhost:8188/api/system/status

# Expected response:
# {
#   "system": {
#     "ram_free_mb": 32000,
#     "ram_free_percent": 75,
#     "vram_free": 10000000000,
#     "vram_total": 24000000000
#   },
#   "models": {...}
# }
```

**Step 3: Configure Ingress**

```yaml
# deploy/k3s/ingress-comfyui.yaml
apiVersion: networking.k8s.io/v1
kind: Ingress
metadata:
  name: comfyui-ingress
  namespace: default
  annotations:
    cert-manager.io/cluster-issuer: letsencrypt-prod
spec:
  ingressClassName: traefik
  tls:
  - hosts:
    - comfyui.fluxibri.lan
    secretName: comfyui-tls
  rules:
  - host: comfyui.fluxibri.lan
    http:
      paths:
      - path: /
        pathType: Prefix
        backend:
          service:
            name: comfyui
            port:
              number: 8188
```

**Step 4: Apply Ingress**

```bash
kubectl apply -f deploy/k3s/ingress-comfyui.yaml

# Verify
kubectl get ingress -n default
```

---

## 🔧 Configuration & Model Management

### Model Directory Structure

```
$MODEL_CACHE/comfyui/
├── models/
│   ├── checkpoints/        # Stable Diffusion models (large, ~4-7GB each)
│   │   ├── sd_xl_base_1.0.safetensors
│   │   └── deliberate-v6.safetensors
│   ├── vae/                # VAE models (encoder/decoder)
│   ├── controlnet/         # ControlNet models (pose, depth, canny, etc.)
│   ├── embeddings/         # Textual inversion embeddings
│   ├── loras/              # LoRA fine-tuning models
│   ├── upscale_models/     # Upscaling models (4x, 8x)
│   └── clip/               # CLIP text encoder
└── outputs/                # Generated images
    ├── 2025-11-09/
    └── ...
```

### Download Models

```bash
# For Docker (manual)
cd ComfyUI/models/checkpoints
wget https://huggingface.co/stabilityai/stable-diffusion-xl-base-1.0/resolve/main/sd_xl_base_1.0.safetensors

# For K3s (via PVC)
# Models should be pre-downloaded and mounted via PersistentVolume
# Size estimation: 50GB+ for multiple SDXL models
```

### Environment Variables

```bash
# .env or .env.local
COMFYUI_ENDPOINT=http://localhost:8188               # Docker
COMFYUI_ENDPOINT=https://comfyui.fluxibri.lan       # K3s
COMFYUI_PORT=8188
COMFYUI_MODELS_PATH=${MODEL_CACHE}/comfyui/models
COMFYUI_OUTPUT_PATH=${MODEL_CACHE}/comfyui/outputs
```

---

## 🔗 Integration: Open WebUI → ComfyUI

### Configuration

**In Open WebUI Settings**:

1. Go to: **Settings** → **Integrations** → **Image Generation**
2. Select Engine: **ComfyUI**
3. Enter URL: `https://comfyui.fluxibri.lan` (K3s) or `http://localhost:8188` (Docker)
4. Click "Connect"

**Verify Integration**:

```bash
# Open WebUI should now show image generation option in chat
# To test:
# 1. Start a chat
# 2. Try prompt: "Generate an image of a sunset over mountains"
# 3. Open WebUI should call ComfyUI API and return generated image
```

### How It Works

```
User: "Generate an image..."
  ↓
Open WebUI chat handler
  ↓
Detects image generation request
  ↓
Sends to ComfyUI API endpoint:
  POST https://comfyui.fluxibri.lan/api/prompt
  {
    "client_id": "webui-1234",
    "prompt": {
      "1": {"class_type": "CheckpointLoader", "inputs": {"ckpt_name": "sd_xl_base_1.0.safetensors"}},
      "2": {"class_type": "CLIP", "inputs": {"ckpt": [1, 0]}},
      "3": {"class_type": "VAE", "inputs": {"ckpt": [1, 0]}},
      "4": {"class_type": "CLIPTextEncode", "inputs": {"text": "sunset over mountains", "clip": [2, 0]}},
      ...
    }
  }
  ↓
ComfyUI processes workflow on GPU
  ↓
Returns: {"prompt_id": "abc-123-xyz"}
  ↓
Open WebUI polls: GET /api/history/abc-123-xyz
  ↓
When complete, returns: {"abc-123-xyz": {"outputs": [{"images": [{"filename": "image.png"}]}]}}
  ↓
Open WebUI displays image in chat
```

---

## 🔗 Integration: n8n → ComfyUI

### Setup n8n Workflow

**1. Create HTTP Node**:

- Node Type: **HTTP Request**
- URL: `https://comfyui.fluxibri.lan/api/prompt` (K3s) or `http://localhost:8188/api/prompt` (Docker)
- Method: **POST**
- Headers:
  - `Content-Type: application/json`
- Body (Example):

```json
{
  "client_id": "n8n-workflow-1",
  "prompt": {
    "1": {
      "class_type": "CheckpointLoader",
      "inputs": {"ckpt_name": "sd_xl_base_1.0.safetensors"}
    },
    "2": {
      "class_type": "CLIPTextEncode",
      "inputs": {
        "text": "{{ $node.Webhook.json.prompt }}",
        "clip": [1, 0]
      }
    },
    "3": {
      "class_type": "KSampler",
      "inputs": {
        "seed": "{{ $node.Webhook.json.seed | default(42) }}",
        "steps": "{{ $node.Webhook.json.steps | default(20) }}",
        "cfg": "{{ $node.Webhook.json.cfg | default(7.5) }}",
        "sampler_name": "euler",
        "scheduler": "normal",
        "positive": [2, 0],
        "model": [1, 0]
      }
    },
    "4": {
      "class_type": "VAEDecode",
      "inputs": {"samples": [3, 0]}
    },
    "5": {
      "class_type": "SaveImage",
      "inputs": {
        "images": [4, 0],
        "filename_prefix": "n8n"
      }
    }
  }
}
```

**2. Poll for Results**:

After submitting prompt, poll ComfyUI for completion:

```javascript
// In n8n Script node
const promptId = $input.all()[0].json.prompt_id;
const endpoint = 'https://comfyui.fluxibri.lan/api/history/' + promptId;

for (let i = 0; i < 120; i++) {
  const response = await fetch(endpoint);
  const data = await response.json();

  if (data[promptId]) {
    return data[promptId].outputs;
  }

  await new Promise(resolve => setTimeout(resolve, 1000)); // Wait 1s
}

throw new Error('ComfyUI workflow timeout');
```

---

## 🎨 Model Selection & Optimization

### Recommended Models (by use case)

| Model | Size | Quality | Speed | Use Case |
|-------|------|---------|-------|----------|
| **SDXL Base 1.0** | 6.9GB | ⭐⭐⭐⭐⭐ | Medium (3-10s) | Professional generation |
| **Deliberate v6** | 5.2GB | ⭐⭐⭐⭐ | Fast (2-5s) | General art/photos |
| **DreamShaper** | 4.3GB | ⭐⭐⭐⭐ | Fast (2-5s) | Portraits, characters |
| **Anime Models** | 3-5GB | ⭐⭐⭐ | Very Fast (1-3s) | Anime art |
| **TinySD v1.1** | 1.5GB | ⭐⭐ | Instant (<1s) | Quick previews |

### Memory Requirements

```
Minimum:
  - 8GB VRAM: Can run SDXL with memory optimization
  - Recommended optimization: --use-pytorch-cross-attention --memory-efficient-attention

Good:
  - 16GB VRAM: Smooth SDXL generation, no optimization needed

Excellent:
  - 24GB+ VRAM (RTX 4090, H100): Multiple models in memory, fast batch generation
```

### GPU Optimization Arguments

```bash
# K3s (in deployment spec)
args: [
  "--listen", "0.0.0.0",
  "--port", "8188",
  "--use-pytorch-cross-attention",  # Memory optimization
  "--memory-efficient-attention",   # Slower but uses less VRAM
  "--preview-method", "latent"       # Skip VAE decode for speed
]

# or for high-VRAM GPUs (RTX 4090)
args: [
  "--listen", "0.0.0.0",
  "--port", "8188",
  "--preview-method", "auto"         # Automatic optimal method
]
```

---

## 🚨 Troubleshooting

### Issue: "CUDA out of memory" error

**Cause**: GPU VRAM insufficient for model
**Solutions**:
1. Use smaller model (TinySD instead of SDXL)
2. Enable memory optimization: `--use-pytorch-cross-attention`
3. Reduce batch size (in workflow)
4. Allocate more GPU VRAM in K3s limits

### Issue: "Model not found" error

**Cause**: Model file not in expected directory
**Solution**:
```bash
# Check model directory exists
ls -la ${MODEL_CACHE}/comfyui/models/checkpoints/

# Verify in ComfyUI UI:
# Nodes → CheckpointLoader → (dropdown should show model name)

# If missing, download:
wget -O ${MODEL_CACHE}/comfyui/models/checkpoints/sd_xl_base_1.0.safetensors \
  https://huggingface.co/stabilityai/stable-diffusion-xl-base-1.0/resolve/main/sd_xl_base_1.0.safetensors
```

### Issue: "ComfyUI server unreachable" from Open WebUI

**Cause**: Wrong endpoint or service not running
**Solutions**:
```bash
# Check service is running
kubectl get svc -n default | grep comfyui
# or for Docker: docker ps | grep comfyui

# Test endpoint
curl https://comfyui.fluxibri.lan/api/system/status  # K3s
curl http://localhost:8188/api/system/status         # Docker

# Check firewall/ingress
kubectl get ingress -n default
kubectl logs -n kube-system -l app=traefik | grep comfyui

# Update Open WebUI configuration with correct endpoint
```

### Issue: Slow image generation (>30s for SDXL)

**Cause**: CPU bottleneck or memory thrashing
**Solutions**:
1. Check GPU utilization: `nvidia-smi` (should be >90%)
2. Reduce context window: Use inference without VAE upscaling
3. Enable batch processing: Queue multiple prompts
4. Check K3s node CPU/memory pressure: `kubectl top nodes`

---

## 📊 Performance Benchmarks

### Typical Generation Times (SDXL)

| Hardware | Model | Steps | Time | Quality |
|----------|-------|-------|------|---------|
| RTX 3090 | SDXL Base | 20 | 4-6s | Excellent |
| RTX 4090 | SDXL Base | 20 | 2-3s | Excellent |
| RTX 4080 | SDXL Base | 20 | 3-5s | Excellent |
| A100 GPU | SDXL Base | 20 | 1-2s | Excellent |
| RTX 3060 | DreamShaper | 15 | 6-8s | Good |

---

## ✅ Deployment Checklist

- [ ] NVIDIA GPU available (nvidia-smi shows device)
- [ ] NVIDIA Container Runtime installed (for Docker)
- [ ] Model files downloaded (50GB+ space required)
- [ ] ComfyUI service deployed (kubectl get pods shows running)
- [ ] Ingress configured (if K3s)
- [ ] Open WebUI integration tested (can generate image)
- [ ] n8n workflows created (if using automation)
- [ ] Resource limits set (K3s deployment specifies GPU)
- [ ] Monitoring enabled (check Prometheus for GPU metrics)
- [ ] Backup strategy for generated images

---

## 📚 Related Documentation

- `UNIFIED_SERVICE_ENDPOINTS_GUIDE.md` - All service URLs
- `INFRASTRUCTURE_INDEX.md` - Complete infrastructure map
- `Prometheus_Stack_Deployment.md` - Monitoring setup
- ComfyUI GitHub: https://github.com/comfyanonymous/ComfyUI
- Stable Diffusion Models: https://huggingface.co/runwayml/stable-diffusion-v1-5

---

**Version**: 1.0
**Last Updated**: 2025-11-09
**Status**: 🟢 Production Ready (GPU required)
