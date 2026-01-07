---
title: "Actionable Next Steps Checklist"
summary: "Clear, prioritized tasks for continuing DX improvements beyond this session"
updated: 2026-01-07
---

# Next Steps Checklist

## 🎯 Session Recap

**What We Completed:**
- ✅ Fixed K3s registry connectivity (all 7 nodes)
- ✅ Analyzed documentation duplication
- ✅ Planned security token rotation

**What We Planned (Not Yet Executed):**
- 📋 Documentation consolidation (6 files → 3-4 focused files)
- 🔐 Secrets cleanup & rotation (4 tokens to generate)

---

## 📋 PRIORITY 1: Documentation Consolidation (Next Session)

**Objective:** Eliminate 150-200 lines of duplication per DRY principle

**Reference:** [DOCUMENTATION_CONSOLIDATION_PLAN.md](./DOCUMENTATION_CONSOLIDATION_PLAN.md)

### Phase 1: Refactor Developer_Onboarding.md (30 min)
- [ ] Open `docs/2_how-to/dev/Developer_Onboarding.md`
- [ ] Find section 3 "Cluster Access (kubeconfig)"
- [ ] Replace detailed code blocks with:
  ```markdown
  **Quick Reference:** See [DX_Quick_Reference section 1](DX_Quick_Reference.md#1-kubectl-access-any-node--cluster)
  
  **Why this matters:** [brief explanation specific to onboarding]
  [context about cluster-wide setup if relevant]
  ```
- [ ] Find section 5 "Distributed BuildKit"
- [ ] Replace buildx commands similarly (link to DX_Quick_Reference section 3)
- [ ] Keep all explanation and onboarding-specific context
- [ ] Update front matter: `updated: 2026-01-XX`
- [ ] Verify links work: `[text](file.md#section)` format correct

### Phase 2: Improve build/README.md (20 min)
- [ ] Open `docs/2_how-to/build/README.md`
- [ ] Add decision tree at top:
  ```markdown
  **What's your use case?**
  - Quick 3-min start → [Quick Start](#quick-start) below
  - Complete guide → [Distributed_Build_Deploy_Guide.md](Distributed_Build_Deploy_Guide.md)
  - Next.js specific issues → [NextJS_Distributed_Build_Troubleshooting.md](NextJS_Distributed_Build_Troubleshooting.md)
  ```
- [ ] Expand "Help & Resources" section with links
- [ ] Update front matter: `updated: 2026-01-XX`

### Phase 3: Update Distributed_Build_Deploy_Guide.md (15 min)
- [ ] Open `docs/2_how-to/build/Distributed_Build_Deploy_Guide.md`
- [ ] Find "Quick Start (5 Minutes)" section
- [ ] Replace with:
  ```markdown
  ## 🎯 Quick Start (5 Minutes)
  
  See [build/README.md](README.md) for quick start.
  
  This guide provides comprehensive details for:
  [rest of guide content...]
  ```
- [ ] Update front matter: `updated: 2026-01-XX`

### Phase 4: Create dev/README.md (20 min)
- [ ] Create new file `docs/2_how-to/dev/README.md`
- [ ] Use same structure as build/README.md:
  ```markdown
  ---
  title: "Development Documentation"
  summary: "Quick reference and complete guides for Fluxibri developers"
  updated: 2026-01-XX
  ---
  
  # Development & DX
  
  **What's your role?**
  - New developer (first setup) → [Developer_Onboarding.md](Developer_Onboarding.md)
  - Quick reference (commands) → [DX_Quick_Reference.md](DX_Quick_Reference.md)
  - Multi-machine developer → [HYBRID_LAPTOP_WORKFLOW.md](HYBRID_LAPTOP_WORKFLOW.md)
  
  [etc...]
  ```

### Phase 5: Validation (15 min)
- [ ] Check all relative links work (click them in editor)
- [ ] Spot-check refactored sections make sense
- [ ] Run markdown linter: `npm run lint` or `make precommit`
- [ ] No content lost (only reorganized)
- [ ] Front matter has title, summary, updated date

### Final: Commit & Merge
```bash
git add docs/
git commit -m "docs: Consolidate build/dev docs per DRY principle

- Refactored Developer_Onboarding.md: link to DX_Quick_Reference (eliminate kubeconfig/buildx duplication)
- Improved build/README.md: add decision tree and comprehensive links
- Updated Distributed_Build_Deploy_Guide.md: reduce quick-start duplication
- Created dev/README.md: single entry point for development docs
- Result: 6 overlapping files → 3-4 focused files with clear hierarchy
- Impact: Faster maintenance, clearer DX, single source of truth for each pattern"

git push origin main
```

---

## 🔐 PRIORITY 2: Generate New Secrets (Can Start Anytime)

**Objective:** Prepare for public release by generating new security tokens

**Reference:** [SECRETS_CLEANUP_ACTION_PLAN.md](./SECRETS_CLEANUP_ACTION_PLAN.md)

### Step 1: Generate HF_TOKEN (Manual, 5 min)
- [ ] Go to https://huggingface.co/settings/tokens
- [ ] Click "New token" → "Generate access token"
- [ ] Scope: `repo` (fine-grained access)
- [ ] Name: `fluxibri-2026-01`
- [ ] Copy new token
- [ ] Store temporarily in secure location (1password, pass, etc.)
- [ ] Update in external secrets system (Vault/ESO) — will be done by ops team

### Step 2: Generate REDIS_PASSWORD (Cluster, 10 min)
- [ ] Open terminal
- [ ] Generate: `NEW_REDIS_PASS=$(openssl rand -base64 32); echo "New REDIS_PASSWORD: $NEW_REDIS_PASS"`
- [ ] Save output securely
- [ ] Update Redis deployment (requires cluster admin access):
  ```bash
  kubectl patch secret redis-credentials \
    -p '{"data":{"password":"'$(echo -n $NEW_REDIS_PASS | base64)'"}}'
  kubectl rollout restart deployment/redis
  ```
- [ ] Verify Redis is Running: `kubectl get pods -l app=redis`

### Step 3: Generate N8N_DB_PASSWORD (Cluster, 10 min)
- [ ] Generate: `NEW_N8N_DB=$(openssl rand -base64 32); echo "New N8N_DB_PASSWORD: $NEW_N8N_DB"`
- [ ] Save output securely
- [ ] Update PostgreSQL:
  ```bash
  kubectl exec -it deployment/postgres -- \
    psql -U postgres -c "ALTER USER n8n WITH PASSWORD '$NEW_N8N_DB';"
  ```
- [ ] Update n8n deployment:
  ```bash
  kubectl set env deployment/n8n DB_POSTGRESDB_PASSWORD="$NEW_N8N_DB"
  kubectl rollout restart deployment/n8n
  ```
- [ ] Verify n8n is Running: `kubectl get pods -l app=n8n`

### Step 4: Generate N8N_BASIC_AUTH_PASSWORD (Cluster, 10 min)
- [ ] Generate: `NEW_N8N_AUTH=$(openssl rand -base64 32); echo "New N8N_BASIC_AUTH_PASSWORD: $NEW_N8N_AUTH"`
- [ ] Save output securely
- [ ] Update n8n deployment:
  ```bash
  kubectl set env deployment/n8n N8N_BASIC_AUTH_PASSWORD="$NEW_N8N_AUTH"
  kubectl rollout restart deployment/n8n
  ```
- [ ] Verify restart: `kubectl get pods -l app=n8n`

### Step 5: Update Documentation
- [ ] Update `docs/2_how-to/secure/Repository_Secrets_Cleanup.md`:
  - Change all 4 TODOs from "⏳ IN PROGRESS" to "✅ DONE (2026-01-XX)"
  - Add dates when each secret was rotated
- [ ] Commit:
  ```bash
  git add docs/
  git commit -m "docs: Update secrets cleanup status (all tokens rotated)"
  git push origin main
  ```

---

## 🧪 PRIORITY 3: Validate Montage-ai Deployment (#3263)

**Objective:** Test that registry fix unblocks montage-ai deployment

**Reference:** Issue #3263

### Prerequisites
- [ ] Registry fix deployed (✅ already done in this session)
- [ ] Documentation consolidation complete (if user working on that)
- [ ] Secrets rotated (if user working on that)

### Test Steps
- [ ] Verify registry accessible: `curl http://192.168.1.12:5000/v2/_catalog`
- [ ] Check all K3s nodes Ready: `kubectl get nodes`
- [ ] Attempt montage-ai deployment (consult #3263 issue for specifics)
- [ ] Monitor pod startup: `kubectl get pods -l app=montage-ai`
- [ ] Check logs for any registry issues: `kubectl logs -f deployment/montage-ai`
- [ ] If successful: Close #3263 or update with success status

---

## 🚫 DEFERRED (Per User Request)

- Issue #3264 (pxltshirt builds) — Deferred
- Issue #3262 (BuildKit cache optimization) — Deferred until #3263 complete

---

## ⚠️ NOT YET (Out of Scope, Future)

### Git History Cleanup (Phase 2 Secrets)
- Install BFG repo-cleaner
- Create mirror clone
- Remove `.env.local.backup*` files
- Force push to origin
- **Blocker:** Requires team notification (force-push affects all developers)

### Pre-Commit Hooks (Phase 3 Secrets)
- Install gitleaks
- Add `.pre-commit-config.yaml`
- Test secret detection
- **Blocker:** CI/CD setup (out of scope for today)

### Operational Secrets Management (Phase 4 Secrets)
- Set up Vault or External Secrets Operator
- Implement quarterly rotation schedule
- Set up audit logs
- **Timeline:** Long-term, before production release

---

## 📊 Estimated Time

| Task | Time | Blocker | Priority |
|------|------|---------|----------|
| Documentation Consolidation (5 phases) | ~100 min | None | 🔴 HIGH |
| Generate New Secrets (5 steps) | ~45 min | None (can do now) | 🔴 HIGH |
| Test Montage-ai Deployment | ~20 min | Depends on montage-ai team | 🟠 MEDIUM |
| Git Cleanup (future) | ~30 min | Team notification | 🔵 LOW |
| **Total (Immediate)** | **~145 min** | **None** | ✅ Ready |

---

## ✅ Success Criteria

**Documentation Consolidation:**
- ✅ All 6 docs properly linked (no orphaned content)
- ✅ Duplication eliminated (patterns referenced, not duplicated)
- ✅ All links working (relative paths correct)
- ✅ Front matter updated (title, summary, updated date)
- ✅ Markdown linting passes

**Secrets Rotation:**
- ✅ All 4 tokens generated and stored securely
- ✅ Redis/N8N deployments restarted with new passwords
- ✅ Documentation updated with completion dates
- ✅ Tokens accessible to ops team (if needed)

**Overall:**
- ✅ No regressions (all cluster services still working)
- ✅ All commits pushed to main
- ✅ Ready for next iteration

---

## 🔗 Quick Links

- **Consolidation Plan:** [DOCUMENTATION_CONSOLIDATION_PLAN.md](./DOCUMENTATION_CONSOLIDATION_PLAN.md)
- **Secrets Plan:** [SECRETS_CLEANUP_ACTION_PLAN.md](./SECRETS_CLEANUP_ACTION_PLAN.md)
- **Session Summary:** [SESSION_2026_01_07_SUMMARY.md](./SESSION_2026_01_07_SUMMARY.md)
- **DX Quick Reference:** [docs/2_how-to/dev/DX_Quick_Reference.md](./docs/2_how-to/dev/DX_Quick_Reference.md)
- **Registry Fix Commit:** fcc7dece9

---

**Status:** ✅ READY FOR EXECUTION  
**Owner:** Next session developer  
**Created:** 2026-01-07  
**Review:** Can start immediately with zero blockers

