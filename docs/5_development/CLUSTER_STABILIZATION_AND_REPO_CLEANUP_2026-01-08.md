---
title: "Cluster Stabilization & Repository Cleanup Guide"
summary: "Best practices (SOTA 2026) for K3s production stability, documentation consolidation (DRY), and repo hygiene"
updated: 2026-01-08
---

# Cluster Stabilization & Repository Cleanup Guide

**Goal:** Move Fluxibri from Phase 2b (multi-arch vLLM) to **production-grade stability** with a clean, maintainable repository.

---

## 📊 Current State Assessment

### Cluster Health (January 2026)
- ✅ 7 nodes, all Ready (1 control-plane, 6 workers)
- ✅ MCP servers operational (filesystem, fetch, git, searxng, sqlite, router)
- ✅ vLLM multi-arch infrastructure ready (Dockerfile, build scripts, deployment manifests)
- ⚠️ **Stability gaps:** Missing monitoring stack, no automated backups, no alerting
- ⚠️ **Documentation bloat:** 22 root-level Markdown files, 70% are status/planning docs
- ⚠️ **Archive overflow:** docs/7_archive/ has 30+ items, many undated and unclear

### Repository Structure Issues
- **Root clutter:** `AGENTS.md`, `AGENTS_V2.md`, `QUICK_REFERENCE.md`, `FULL_STACK_DEPLOYMENT_PLAN.md`, etc.
  - Many are drafts, planning docs, or superseded by newer versions
  - Unclear which is canonical (e.g., both `AGENTS.md` and `AGENTS_V2.md` exist)
- **Documentation duplication:** Multiple guides for same topic (e.g., 3 deployment guides)
- **Archive naming inconsistency:** Some dated (`*_2026-01-06.md`), some not
- **Missing indexes:** Hard to navigate docs/7_archive/ - no master index

---

## 🎯 Phase 3: Cluster Stabilization (RECOMMENDED)

### Priority 1: Monitoring & Observability (Week 1)

#### 1.1 Deploy Prometheus + Grafana Stack
```bash
# Prerequisites
kubectl create namespace monitoring
kubectl apply -f deploy/k3s/core/prometheus/

# Verify
kubectl get pods -n monitoring
kubectl port-forward svc/prometheus -n monitoring 9090:9090
kubectl port-forward svc/grafana -n monitoring 3000:3000
```

**Why:** 
- Real-time visibility into cluster metrics
- Early warning for resource exhaustion
- Performance baselines for multi-arch comparison

**Key Metrics to Track:**
- Node CPU/memory/disk usage (per architecture)
- vLLM inference latency (AMD vs Jetson vs T14s)
- Pod restart counts (early failure detection)
- API response times (health check)

**Best Practices (SOTA 2026):**
- ✅ Prometheus retention: 30+ days (production)
- ✅ Grafana multi-user mode with RBAC
- ✅ ServiceMonitor CRDs for auto-discovery
- ✅ AlertManager for Slack/email notifications
- ✅ Recording rules for common queries (optimize query performance)

#### 1.2 Deploy Kepler (Energy Monitoring)
```bash
# Per-pod power attribution across all 7 nodes
kubectl apply -f deploy/k3s/core/kepler/
kubectl logs -f -n kepler daemonset/kepler
```

**Why:** 
- Track actual energy consumption per workload
- Validate sustainability claims
- Identify power-hungry services

**Integration with Grafana:**
- `energy_usage_per_pod` metric
- Dashboard: "Energy Efficiency by Architecture"

---

### Priority 2: Backup & Recovery (Week 1-2)

#### 2.1 Database Backups (etcd, Prometheus, Grafana)
```bash
# Automated daily backups to NFS
kubectl apply -f deploy/k3s/core/backup/

# Verify backup schedule
kubectl get cronjob -A | grep backup
```

**Critical Components:**
- **etcd** (K3s control plane state)
- **Prometheus** (metrics retention)
- **Grafana** (dashboards, datasources)
- **Local registry** (image repository)

**Best Practices:**
- ✅ Automated daily snapshots (3am UTC)
- ✅ Retention: 30-day rolling window
- ✅ Offsite backup to Hetzner (weekly)
- ✅ Recovery test monthly (not just backup verification)
- ✅ Clear runbook for disaster recovery

#### 2.2 Model Caching & Persistent Storage
```bash
# Verify NFS PVCs are healthy
kubectl get pvc -A | grep -E "models|cache"

# Check disk usage per node
df -h /models  # On each node
```

**Risk:** Model downloads (5-15GB) + recompilation on node failure
**Solution:** 
- Shared NFS cache: /mnt/nfs-models (192.168.1.16:/mnt/nfs-models)
- Local node cache: 100Gi per-pod via local-path provisioner
- Model pull parallelization across 3 nodes (first pod triggers download, others use cached)

---

### Priority 3: Network Resilience (Week 2)

#### 3.1 DNS Resilience (CoreDNS + NodeLocal DNSCache)
```bash
# Verify CoreDNS is running and healthy
kubectl get pods -n kube-system -l k8s-app=kube-dns
kubectl logs -f -n kube-system -l k8s-app=kube-dns

# Deploy NodeLocal DNSCache (caching on each node)
kubectl apply -f deploy/k3s/core/networking/dns-resilience/
```

**Best Practices:**
- ✅ External DNS fallback (8.8.8.8, 1.1.1.1)
- ✅ /etc/rancher/k3s/resolv.conf on all nodes (external-first)
- ✅ NodeLocal DNSCache with iptables redirect
- ✅ Health checks on CoreDNS with auto-restart

**Test CoreDNS Failure:**
```bash
# Kill CoreDNS pod and verify services still work
kubectl delete pod -n kube-system -l k8s-app=kube-dns
# Wait 30s for auto-restart
kubectl exec -it <pod> -- nslookup kubernetes.default  # Should resolve via node-local cache
```

#### 3.2 Network Policies (Zero-Trust)
```bash
# Define egress/ingress rules per namespace
kubectl apply -f deploy/k3s/core/networking/network-policies/

# Verify connectivity
kubectl run test-pod --image=busybox -it --restart=Never -- wget -O- http://service-name
```

**Gradual Rollout:**
- Phase 1: Audit (log violations, don't enforce)
- Phase 2: Monitor (enable enforcement, track issues)
- Phase 3: Lock down (strict policies per service)

---

### Priority 4: Automation & Operational Readiness (Week 2-3)

#### 4.1 Kubernetes Probes (Liveness + Readiness)
```yaml
# SOTA 2026: All deployments MUST have:
livenessProbe:
  httpGet:
    path: /health
    port: 8000
  initialDelaySeconds: 30
  periodSeconds: 10
  
readinessProbe:
  httpGet:
    path: /ready
    port: 8000
  initialDelaySeconds: 5
  periodSeconds: 5
  failureThreshold: 2
```

**Impact:** Automatic pod restart on failure, prevents cascading failures

#### 4.2 Resource Quotas & Limits
```bash
# Set namespace quotas (prevent resource hogging)
kubectl apply -f deploy/k3s/core/resource-quotas/

# Verify
kubectl describe resourcequota -A
```

**Per-Namespace Quotas:**
```yaml
cpu: 8
memory: 32Gi
pods: 50
persistentvolumeclaims: 5
```

#### 4.3 Pod Disruption Budgets (PDB)
```bash
# Ensure services survive node maintenance
kubectl apply -f deploy/k3s/core/pod-disruption-budgets/

# Test: safely drain a node
kubectl drain <node> --ignore-daemonsets --delete-emptydir-data
```

---

## 🗂️ Phase 4: Repository Cleanup (CRITICAL)

### Goal: Make repo navigable & maintainable

**Current State:** 22 root files, 70% status/planning docs → **Chaotic, unclear**

**Target State:** 3-5 root files (clear purpose), rest in docs/ → **Clean, professional**

### Step 1: Consolidate Root Documentation

#### What to Keep in Root
```
/root/
├── README.md               ← Project overview (copy from docs/README.md)
├── AGENTS_V2.md            ← Canonical agent guidelines (KEEP - master reference)
├── .github/copilot-instructions.md  ← Quick reference for Copilot (already good)
├── LICENSE
├── NOTICE
├── CHANGELOG.md            ← Release notes
└── (Makefiles, config files)
```

#### What to Archive (Move to docs/7_archive/)
```
ARCHIVE_PATTERN: <filename>_<YYYY-MM-DD>.md

Examples:
- AGENTS.md → docs/7_archive/AGENTS_v1_2025-12-15.md
- QUICK_REFERENCE.md → docs/7_archive/QUICK_REFERENCE_2026-01-06.md
- FULL_STACK_DEPLOYMENT_PLAN.md → docs/7_archive/FULL_STACK_DEPLOYMENT_PLAN_2025-12-20.md
- NEXT_STEPS_CHECKLIST.md → docs/5_development/NEXT_STEPS_CHECKLIST_2026-01-08.md (if active)
- ARCHITECTURE.md → docs/4_explanation/ (if technical)
- FEATURES.md → docs/6_business/ (if marketing)
```

**Decision Matrix:**

| File | Keep? | Rationale | New Location |
|------|-------|-----------|--------------|
| README.md | ✅ Keep | Project entry point | Root (canonical) |
| AGENTS_V2.md | ✅ Keep | Master agent guidelines | Root (read frequently) |
| AGENTS.md | ❌ Archive | v1 superseded by V2 | docs/7_archive/AGENTS_v1_2025-12-15.md |
| QUICK_REFERENCE.md | ❌ Archive | Content merged into AGENTS_V2.md | docs/7_archive/QUICK_REFERENCE_2026-01-06.md |
| FULL_STACK_DEPLOYMENT_PLAN.md | ❌ Archive | Planning doc, superseded | docs/7_archive/DEPLOYMENT_PLANS_2026-01-08/ |
| ARCHITECTURE.md | ? | Check if technical | docs/4_explanation/Architecture.md |
| FEATURES.md | ❌ Archive | Product/marketing → business docs | docs/6_business/FEATURES.md |
| PHASE_3_COMPLETION_SUMMARY.txt | ❌ Archive | Historical status | docs/7_archive/status/ |
| NEXT_STEPS_CHECKLIST.md | ✅ Keep (maybe) | Active tracking → docs/5_development/ |

### Step 2: Clean Up docs/7_archive/

**Current Problem:**
- 30+ undated and loosely organized files
- Mixed purposes (build guides, deployment plans, migrations, status reports)
- No master index

**Solution:**

```
docs/7_archive/
├── README.md (NEW - Master index with categories)
├── 2026-01-08-build-consolidation/
│   └── (existing: build docs from Dec 2025)
├── 2026-01-08-deployment-plans/
│   ├── FULL_STACK_DEPLOYMENT_PLAN_2026-01-08.md
│   ├── Multinode_Setup_Plan_2025-11-10.md
│   └── README.md (index of these)
├── 2026-01-08-status-reports/
│   ├── SESSION_2026_01_07_SUMMARY.md
│   ├── PHASE_2B_IMPLEMENTATION_COMPLETE_2026-01-07.md
│   ├── README.md (index: what happened, when)
│   └── DEPRECATED.md (list of clearly dead docs)
├── 2026-01-08-migrations/
│   ├── DEVELOPER_FEEDBACK_RESOLUTION_2026-01-07.md
│   ├── MCP_SEARXNG_NAMESPACE_MIGRATION_SUCCESS_2026-01-07.md
│   ├── README.md
│   └── ...
└── legacy-kubeai/ (legacy deployment mode, pre-K3s)
```

**Master Archive Index (docs/7_archive/README.md):**

```markdown
# Archive Index (Dated Historical Documents)

## Purpose
Historical documents, closed projects, and superseded guides.
**All files here are dated and should not be used for current work.**

## Categories

### Build & Deployment Planning (2025-12-20 to 2026-01-08)
- **FULL_STACK_DEPLOYMENT_PLAN_2026-01-08.md** - Multi-phase deployment strategy
- **build-consolidation/** - Consolidated multi-arch build docs (Dec 2025)

### Status & Completion Reports (2026-01-06 to 2026-01-07)
- **PHASE_2B_IMPLEMENTATION_COMPLETE_2026-01-07.md** - Multi-arch vLLM completion summary
- **SESSION_2026_01_07_SUMMARY_2026-01-07.md** - Daily standup from Jan 7
- **PRIORITY_2_COMPLETION_SUMMARY_2026-01-07.md** - Task closure report

### Migrations & Major Changes (2026-01-05 to 2026-01-07)
- **MCP_SEARXNG_NAMESPACE_MIGRATION_SUCCESS_2026-01-07.md** - Migration from default→search namespace
- **DEVELOPER_FEEDBACK_RESOLUTION_2026-01-07.md** - Feedback processing

### Pre-K3s Legacy (2025-11 and earlier)
- **HETEROGENEOUS_SWARM_DESIGN_2025-11-10.md** - Docker Compose multi-node architecture
- **kubeai_legacy/** - KubeAI deployment mode (replaced by Exo)

## How to Use This Archive

✅ **DO:**
- Search by date if you remember when something happened
- Use for historical context (what changed, why)
- Reference completed milestones
- Extract lessons learned (in 4_explanation/)

❌ **DON'T:**
- Copy commands from here without verifying they're current
- Use as deployment guides (use docs/2_how-to/ instead)
- Assume anything here is active
- Link from active docs to archive (use canonical docs instead)

## Cleanup Schedule

- **Weekly:** Archive new status docs with date suffix
- **Monthly:** Review and consolidate similar archives
- **Quarterly:** Move truly legacy content (>6 months) to deep archive

**Last Updated:** 2026-01-08
**Archivists:** Fluxibri Core Team
```

### Step 3: Create Documentation Navigation Hub

**File:** `docs/5_development/DOCUMENTATION_STRUCTURE_AND_NAVIGATION.md`

```markdown
# Documentation Structure & Navigation (SOTA 2026)

## Overview

Fluxibri documentation is organized by **purpose** (Diátaxis framework), not by topic.
This makes it easy to find what you need in <5 minutes.

## Quick Decision Tree

### "I'm deploying X for the first time"
→ docs/1_tutorials/Complete_Setup_Guide.md OR docs/2_how-to/deploy/[specific guide]

### "Something's broken"
→ docs/2_how-to/troubleshoot/ → Search by symptom

### "I need to understand architecture"
→ AGENTS_V2.md (cluster topology) → docs/4_explanation/ (concepts)

### "I'm looking for command reference"
→ .github/copilot-instructions.md OR docs/3_reference/

### "I need historical context"
→ docs/7_archive/README.md (dated index)

## Directory Purposes

### docs/1_tutorials/
**Learning-oriented** – Step-by-step guides for new users
- Complete_Setup_Guide.md (start-to-finish K3s setup)
- Multi_Node_Setup.md (scale from 1→7 nodes)

### docs/2_how-to/
**Task-oriented** – Solve a specific problem
- **deploy/** – Get services running (Open WebUI, vLLM, SearXNG, etc.)
- **troubleshoot/** – Fix common issues
- **configure/** – Environment variables, secrets, persistence
- **monitor/** – Observability and alerts
- **secure/** – TLS, RBAC, network policies
- **ops/** – Backup, recovery, maintenance

### docs/3_reference/
**Information-oriented** – Specs, APIs, quick lookup
- CLI_Reference.md
- Kubernetes_API_Reference.md
- Environment_Variables.md
- Metrics_Reference.md

### docs/4_explanation/
**Understanding-oriented** – Why we built it this way
- Architecture.md (7-node topology, why K3s, why multi-arch)
- Design_Decisions.md (why MCP over HTTP gateway, why TinyLlama for testing)
- Performance_Analysis.md (benchmarks by architecture)

### docs/5_development/
**For contributors** – Building & testing Fluxibri itself
- Development_Workflow.md
- Testing_Strategy.md
- Code_Quality_Standards.md

### docs/6_business/
**Strategic** – Vision, roadmap, legal
- VISION.md
- ROADMAP.md
- SUSTAINABILITY.md

### docs/7_archive/
**Historical** – Dated status docs, superseded guides, legacy deployments
- README.md (master index with categories)
- [2026-01-08-*]/ (categorized by topic+date)

## Canonical Sources (Don't Duplicate)

| Topic | Canonical Source | Why There |
|-------|------------------|-----------|
| Cluster topology | AGENTS_V2.md | Read every session |
| Quick commands | .github/copilot-instructions.md | Copy-paste friendly |
| Deployment steps | docs/2_how-to/deploy/ | Organized by service |
| API specs | docs/3_reference/ | Lookup reference |
| Architecture rationale | docs/4_explanation/ | Educational |
| Build system | docs/2_how-to/build/ | Task-oriented |

## Common Mistakes to Avoid

❌ **DON'T:** Link to docs/7_archive/ from active docs (link to canonical instead)  
❌ **DON'T:** Duplicate content (link to canonical doc instead)  
❌ **DON'T:** Keep multiple versions of same doc (archive old, keep new)  
❌ **DON'T:** Forget to update frontmatter (`title`, `summary`, `updated`)  

✅ **DO:** Use short stubs that point to canonical docs  
✅ **DO:** Archive status reports with date suffix  
✅ **DO:** Link between related docs (e.g., troubleshooting → deployment guide)  
✅ **DO:** Keep docs close to code (e.g., deploy/k3s/README.md for IaC)  

---

**Last Updated:** 2026-01-08
```

### Step 4: Execute Cleanup (Script)

**File:** `scripts/ops/consolidate-docs.sh`

```bash
#!/bin/bash
# Consolidate root docs, archive status reports, clean up 7_archive/

set -e

ARCHIVE_DIR="docs/7_archive"
ARCHIVE_DATE=$(date +%Y-%m-%d)

# 1. Archive outdated root docs
echo "📦 Archiving outdated root documentation..."
for file in AGENTS.md QUICK_REFERENCE.md FULL_STACK_DEPLOYMENT_PLAN.md; do
  if [[ -f "$file" ]]; then
    mv "$file" "$ARCHIVE_DIR/LEGACY_${file}_${ARCHIVE_DATE}.md"
    echo "  ✓ Archived $file"
  fi
done

# 2. Organize archive by category
echo "📂 Organizing archive by category..."
mkdir -p "$ARCHIVE_DIR"/{deployment-plans,status-reports,migrations,legacy-kubeai}

# Move status reports
for file in SESSION_*.md PHASE_*_COMPLETE*.md PRIORITY_*_SUMMARY.md; do
  [[ -f "$ARCHIVE_DIR/$file" ]] && mv "$ARCHIVE_DIR/$file" "$ARCHIVE_DIR/status-reports/"
done

# 3. Create master archive index
cat > "$ARCHIVE_DIR/README.md" << 'EOF'
# Archive Index

All files here are dated. Use for historical context only.
See docs/5_development/DOCUMENTATION_STRUCTURE_AND_NAVIGATION.md for current docs.

## Categories

- **deployment-plans/** – Planning docs and proposals
- **status-reports/** – Completion reports and weekly summaries  
- **migrations/** – Migration guides (completed projects)
- **legacy-kubeai/** – Pre-K3s architecture
- **build-consolidation/** – Build system evolution

Last updated: $(date)
EOF

echo "✅ Cleanup complete. See $ARCHIVE_DIR/README.md"
```

---

## 🔒 Production Hardening Checklist

### Security (Priority 1)

- [ ] Enable Pod Security Standards (restricted)
- [ ] Configure RBAC (service accounts per deployment)
- [ ] Enable Network Policies (zero-trust)
- [ ] TLS for all external services (cert-manager + Let's Encrypt)
- [ ] Secrets encryption at rest (`encryption-provider` in K3s)
- [ ] Regular security audits (Kubesec, kube-bench)

### Reliability (Priority 1)

- [ ] Health checks on all pods (liveness + readiness probes)
- [ ] Resource quotas per namespace (prevent hogging)
- [ ] Pod Disruption Budgets (maintain availability during updates)
- [ ] Automated backups (daily etcd, weekly offsite)
- [ ] Disaster recovery runbook (test monthly)

### Observability (Priority 2)

- [ ] Prometheus + Grafana (metrics and dashboards)
- [ ] Kepler (energy tracking)
- [ ] AlertManager (Slack/email notifications)
- [ ] Centralized logging (optional: Loki + Promtail)
- [ ] Audit logging (K3s API server actions)

### Operations (Priority 2)

- [ ] Update strategy (rolling updates, canary for critical services)
- [ ] Backup/restore procedures (tested monthly)
- [ ] Incident response playbook
- [ ] Regular updates (security patches, K3s upgrades)
- [ ] Capacity planning (monitor trends, scale before hitting limits)

---

## 📈 Recommended Timeline

```
Week 1 (Now - Jan 15):
  ✅ Deploy Prometheus + Grafana
  ✅ Configure basic health checks
  ✅ Start backup automation
  ✅ Begin repo cleanup (archive outdated docs)

Week 2 (Jan 15 - Jan 22):
  ✅ Deploy Kepler (energy monitoring)
  ✅ Configure Network Policies (audit mode)
  ✅ Finish repo cleanup + create navigation guide
  ✅ Document runbooks (backup recovery, incident response)

Week 3+ (Jan 22 onwards):
  ✅ Hardening sprints (Pod Security, RBAC enforcement)
  ✅ Performance optimization (resource sizing per service)
  ✅ Load testing (stress cluster, measure max capacity)
  ✅ Security audit (Kubesec, kube-bench)
```

---

## 📚 Related Documentation

- **Cluster Deployment:** docs/2_how-to/deploy/K3s_Production_Deployment_Guide.md
- **Monitoring Setup:** docs/2_how-to/monitor/K3s_Monitoring_Guide.md
- **Backup Strategy:** docs/2_how-to/ops/Backup_and_Disaster_Recovery.md
- **Network Security:** docs/2_how-to/secure/Network_Security.md
- **Troubleshooting:** docs/2_how-to/troubleshoot/

---

**Last Updated:** 2026-01-08  
**Status:** Recommended for Phase 3 (after multi-arch vLLM deployment)  
**Estimated Implementation Time:** 3-4 weeks  
**Impact:** Production-grade reliability + maintainable codebase
