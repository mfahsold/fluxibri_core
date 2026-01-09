---
title: "Open WebUI Local Setup Guide"
updated: 2026-01-09
---

# Open WebUI Local Setup Guide

**Audience:** Developers and power users running Fluxibri locally (no
TLS, no reverse proxy)

**Goal:** Get Open WebUI running with Fluxibri's **KubeAI** gateway in 5
minutes with secure defaults (no TLS, local-only).

------------------------------------------------------------------------

# # Quick Start (TL;DR)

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

# # Understanding PersistentConfig (CRITICAL)

Open WebUI uses a **PersistentConfig** system where certain environment
variables are:

-   ✅ **Loaded on first launch** from `.env` / `.env.local`
-   ❌ **Ignored on subsequent launches** (values stored in database)

**PersistentConfig Variables** (incomplete list): - `ENABLE_SIGNUP` -
`DEFAULT_USER_ROLE` - `WEBUI_URL` - `ENABLE_LOGIN_FORM` - Most UI and
feature toggles

# ## How to Update After First Launch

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

# ## Best Practice

**Set all environment variables BEFORE first `docker compose up`**

This ensures your desired configuration is locked in on first launch.

------------------------------------------------------------------------

# # Initial Setup Workflow

# ## Step 1: Configure Environment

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

# ## Step 2: Start Stack

``` bash
./fluxibri up --quick
```

**Expected output:**

    ✓ Redis ready
    ✓ Orchestrator ready
    ✓ Retriever ready
    ✓ Workers registered (3/3)
    ✓ Open WebUI ready (http://localhost:3000)

# ## Step 3: Create First Admin Account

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

# ## Step 4: Signup Auto-Disables (Security Feature)

After first registration, `ENABLE_SIGNUP` automatically becomes `false`.

**Why?** Prevents unauthorized user registration on your local instance.

**To add more users:**

**Option 1: Admin Panel** (Recommended):

    http://localhost:3000/admin/users → "Add User"

**Option 2: Re-enable Signup** (Temporary):

    http://localhost:3000/admin → Toggle "Enable New Sign Ups" → ON

(Friends can now self-register, then disable again)

# ## Step 5: Configure Admin Panel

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

# # User Permissions Configuration (Advanced)

Open WebUI provides granular control over user capabilities.

# ## Permission Categories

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

# ## Managing via Admin Panel

**Per-User Permissions:**

    http://localhost:3000/admin/users → Select user → Edit permissions

**Group-Based Permissions:**

    http://localhost:3000/admin/groups → Create group → Set permissions

# ## Example: Restrict File Uploads

**Before First Launch:**

``` bash
# .env.local
USER_PERMISSIONS_CHAT_FILE_UPLOAD=false
```

**After First Launch:**

    Admin Panel → Settings → User Permissions → Chat → File Upload → OFF

------------------------------------------------------------------------

# # Security Best Practices

# ## ✅ DO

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
scripts/ops/generate_local_certs.sh --hosts "openwebui.fluxibri.lan,open-webui.kubeai-system.svc.cluster.local,open-webui" --name openwebui
```

2. The script creates and applies a Kubernetes TLS secret `openwebui-tls` (namespace: `kubeai-system`). The Open WebUI `Deployment` mounts this secret into `/certs` and automatically sets `TLS_CERT` and `TLS_KEY` env variables if those files exist.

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

# ## ❌ DON'T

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

# # Troubleshooting

# ## Issue: "Cannot log in after first setup"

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

# ## Issue: "Signup disabled, can't create second account"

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

# ## Issue: "New users stuck in 'pending' status"

**Symptom:** Users register but can't access UI

**Cause:** `DEFAULT_USER_ROLE=pending` (requires manual admin approval)

**Fix (Before First Launch):**

``` bash
# .env.local
DEFAULT_USER_ROLE=user  # Auto-activate
```

**Fix (After First Launch):**

    Admin Panel → Users → Select user → Change role to "user" → Save

# ## Issue: "Environment variable changes not applied"

**Symptom:** Changed ENV but UI still shows old values

**Cause:** PersistentConfig system (ENV only loads on first launch)

**Fix:**

    Admin Panel → Change settings via UI (recommended)
    OR
    .env.local → ENABLE_PERSISTENT_CONFIG=false → Restart

# ## Issue: "Admin can't see user chats (Privacy concern)"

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

# # Phase 2/3 Preview: OAuth/SSO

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

# # Summary: Phase 1 Configuration Checklist

# ## Before First Launch

-   [ ] Generate secure `WEBUI_SECRET_KEY` (`openssl rand -base64 32`)
-   [ ] Set `DEFAULT_USER_ROLE=user` (auto-activate users)
-   [ ] Set `ENABLE_ADMIN_CHAT_ACCESS=false` (privacy-first)
-   [ ] Optional: `ENABLE_COMMUNITY_SHARING=false` (no external sharing)
-   [ ] Start stack: `./fluxibri up --quick`

# ## During First Launch

-   [ ] Access http://localhost:3000
-   [ ] Create first admin account (auto-admin)
-   [ ] Verify signup auto-disabled

# ## After First Launch

-   [ ] Configure admin panel (http://localhost:3000/admin)
-   [ ] Add additional users (if needed)
-   [ ] Set user permissions
-   [ ] Test KubeAI integration (`llmd-micro`, `llmd-small`, `llmd-big`
    models via `/v1/models` or admin panel)

# ## Validation

-   [ ] All users can log in
-   [ ] Chat interface works
-   [ ] Models respond (KubeAI tiers)
-   [ ] Admin panel accessible
-   [ ] No security warnings

------------------------------------------------------------------------

# # References

-   **Open WebUI Documentation:** https://docs.openwebui.com
-   **Environment Variables:**
    https://docs.openwebui.com/getting-started/env-configuration/
-   **Fluxibri Configuration:**
    `docs/2_how-to/deploy/OPEN_WEBUI_KubeAI_Configuration.md` (canonical KubeAI gateway setup)
-   **Docker Compose:** `deploy/compose/docker-compose.yml`
-   **Phase 1 Implementation:** `docs/7_archive/legacy/implementations/PHASE1_IMPLEMENTATION_ROADMAP.md`

------------------------------------------------------------------------

# # Support

**Issues?** Check troubleshooting section first.

**Still stuck?** File an issue with: - Environment: `.env.local` (redact
secrets) - Logs: `docker logs compose-open-webui-1 --tail=50` - Browser
console errors (F12 → Console) - Expected vs actual behavior
