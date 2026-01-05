---
title: "Immediate Action Plan - Next Steps"
summary: "Concrete next steps to deploy security, baseline, and MCP improvements"
updated: 2026-01-06
---

# Immediate Action Plan - Implementation Next Steps

## Phase 1: Registry TLS Deployment (THIS WEEK)

**Goal:** Proper HTTPS registry accessible to all 7 K3s nodes  
**Duration:** 5-10 minutes execution + waiting for K3s restarts  
**Risk:** Low (idempotent, can re-run if issues)

### Step 1.1: Execute Registry TLS Setup Script

```bash
cd /home/codeai/fluxibri_core
bash deploy/k3s/registry-tls-secure/setup-registry-tls.sh
```

**What happens:**
1. Generates self-signed TLS certificate
2. Deploys to all 7 nodes via SSH
3. Restarts K3s services
4. Validates setup

**Expected output:**
```
✅ All nodes configured
📋 Files deployed:
   • /etc/rancher/k3s/registries.yaml (all nodes)
   • /etc/rancher/k3s/registry-tls/registry.crt (all nodes)
   • etc.
```

### Step 1.2: Verify Setup

```bash
# Check all nodes Ready
kubectl get nodes
# Expected: All 7 nodes with v1.34.3+k3s1, Ready status

# Check registry certificate
echo | openssl s_client -connect 192.168.1.12:5000 2>/dev/null | \
  openssl x509 -noout -text | grep -E "CN=|Not After|DNS:"

# Expected: CN=registry.fluxibri.lan, valid 365 days, multiple DNS/IP SANs
```

### Step 1.3: Test Image Push/Pull

```bash
# From control plane (or any node)
ssh codeai@192.168.1.12

# Test push (if you have docker image ready)
docker tag myimage:latest 192.168.1.12:5000/myimage:latest
docker push 192.168.1.12:5000/myimage:latest

# Test pull from pod
kubectl run --rm -it test-pull --image=192.168.1.12:5000/myimage:latest sh
```

---

## Phase 2: Node Baseline Framework (NEXT WEEK)

**Goal:** Establish consistent baseline across all 7 nodes  
**Duration:** 2-3 hours initial setup + 5 min daily validation  
**Risk:** Low-Medium (non-destructive audits, optional corrections)

### Step 2.1: Create Bootstrap Script

**File:** `scripts/bootstrap-node.sh`

Based on template in `docs/2_how-to/setup/Node_Baseline_Consistency.md`:

```bash
#!/bin/bash
# Bootstrap a new node to join the cluster

NODE_IP="${1:?Usage: bootstrap-node.sh <IP>}"
NODE_USER="${2:-codeai}"

echo "🚀 Bootstrapping node $NODE_IP..."

# Phase 1: Validate SSH access
ssh "$NODE_USER@$NODE_IP" "echo OK" || exit 1

# Phase 2: Install baseline packages
ssh "$NODE_USER@$NODE_IP" << 'EOF'
sudo apt update
sudo apt install -y curl wget git htop jq docker.io
EOF

# Phase 3: Configure user accounts (if needed)
# ... (see full template in docs)

# Phase 4: Join K3s cluster
# ... (see full template in docs)

# Phase 5: Validate
kubectl get node
```

### Step 2.2: Create Consistency Audit Script

**File:** `scripts/audit-cluster-consistency.sh`

```bash
#!/bin/bash
# Daily consistency check against baseline

NODES=(
  "codeai@192.168.1.12"
  "codeaijetson@192.168.1.15"
  "codeai@192.168.1.16"
  "codeai@192.168.1.17"
  "codeai@192.168.1.37"
  "codeai@192.168.1.157"
  "codeai@192.168.1.237"
)

for NODE in "${NODES[@]}"; do
  echo "Checking $NODE..."
  
  # Check user account
  ssh "$NODE" "id codeai &>/dev/null && echo '✅ codeai' || echo '❌ codeai missing'"
  
  # Check docker
  ssh "$NODE" "docker --version | grep -q Docker && echo '✅ docker' || echo '❌ docker missing'"
  
  # Check K3s version
  ssh "$NODE" "kubectl version --short | grep -q v1.34 && echo '✅ K3s v1.34' || echo '⚠️  K3s differs'"
done
```

### Step 2.3: Run on Existing 7 Nodes

```bash
# Validate current state
bash scripts/audit-cluster-consistency.sh

# Expected output: Mix of ✅ and ⚠️ (not ❌)
# Document any differences

# Optional: Fix non-compliant nodes
# (for each node with issues, run bootstrap)
bash scripts/bootstrap-node.sh 192.168.1.16 codeai
```

### Step 2.4: Add to Cron for Daily Validation

```bash
# Add to crontab
crontab -e

# Add line:
0 6 * * * /path/to/audit-cluster-consistency.sh > /var/log/cluster-audit.log

# Verify
crontab -l
```

---

## Phase 3: MCP Server Deployment (NEXT WEEK)

**Goal:** Deploy official Anthropic MCP servers to K3s  
**Duration:** 10-15 minutes  
**Risk:** Low (no existing MCP gateway to replace, new deployment)

### Step 3.1: Create MCP Server Deployments

**Directory:** `deploy/k3s/core/mcp-servers/`

Create Kubernetes manifests (templates in `docs/2_how-to/setup/MCP_SOTA_Open_Source_Deployment.md`):

- `kustomization.yaml` - Aggregates all resources
- `namespace.yaml` - Create default namespace (or use existing)
- `mcp-filesystem-deployment.yaml` - Filesystem server
- `mcp-fetch-deployment.yaml` - Fetch/HTTP server
- `mcp-git-deployment.yaml` - Git server
- `mcp-sqlite-deployment.yaml` - SQLite server
- `mcp-puppeteer-deployment.yaml` - Browser automation
- `mcp-router-deployment.yaml` - Simple gateway router
- `mcp-router-service.yaml` - Router ClusterIP service

### Step 3.2: Deploy to K3s

```bash
# Deploy all MCP servers
kubectl apply -k deploy/k3s/core/mcp-servers/

# Check status
kubectl get pods -l app=mcp-*
kubectl get svc -l app=mcp-*

# Expected: 6 deployments, router service on port 8200
```

### Step 3.3: Test Router

```bash
# Health check
curl http://mcp-router.default.svc.cluster.local:8200/health
# Expected: {"status": "ok"}

# Test filesystem server via router
curl -X POST http://mcp-router.default.svc.cluster.local:8200/mcp \
  -H "Content-Type: application/json" \
  -d '{"method": "resources/list", "params": {"path": "/"}}'
# Expected: List of files/directories
```

### Step 3.4: Configure AI Agents

**GitHub Copilot (VSCode `settings.json`):**
```json
{
  "github.copilot.advanced": {
    "mcp": {
      "servers": {
        "fluxibri": {
          "url": "http://mcp-router.default.svc.cluster.local:8200"
        }
      }
    }
  }
}
```

**Claude / Cline (`~/.config/Code/User/globalStorage/saoudrizwan.claude-dev/settings/cline_mcp_settings.json`):**
```json
{
  "mcpServers": {
    "fluxibri": {
      "command": "curl",
      "args": ["-X", "POST", "http://mcp-router.default.svc.cluster.local:8200/mcp", "-H", "Content-Type: application/json", "-d", "@-"],
      "disabled": false
    }
  }
}
```

**Cursor / Continue.dev (`settings.json`):**
```json
{
  "mcp": {
    "servers": {
      "fluxibri": {
        "url": "http://mcp-router.default.svc.cluster.local:8200"
      }
    }
  }
}
```

---

## Phase 4: Documentation & Integration (THIS WEEK)

**Goal:** Ensure all documentation is current and integrated  
**Duration:** 2-3 hours  
**Risk:** None (documentation only)

### Step 4.1: Update README Links

In `README.md`, add:

```markdown
## Security & Infrastructure

- [Registry TLS/HTTPS Setup](docs/2_how-to/setup/Registry_TLS_Complete_Setup.md) - Secure Docker registry for K3s
- [Node Baseline & Consistency](docs/2_how-to/setup/Node_Baseline_Consistency.md) - Unified cluster baseline
- [MCP Server Deployment](docs/2_how-to/setup/MCP_SOTA_Open_Source_Deployment.md) - AI agent integration
- [Complete Overhaul Summary](docs/CLUSTER_SECURITY_OVERHAUL_2026.md) - Full January 2026 improvements

## AI Agent Setup

- GitHub Copilot: See [AGENTS.md](AGENTS.md)
- Claude/Cline: See [copilot-instructions.md](.github/copilot-instructions.md)
- Cursor/Continue: See [MCP Deployment Guide](docs/2_how-to/setup/MCP_SOTA_Open_Source_Deployment.md)
```

### Step 4.2: Verify All Documentation Links

```bash
# Check all markdown files for broken links
for f in docs/**/*.md; do
  grep -o '\[.*\](.*\.md)' "$f" | cut -d'(' -f2 | cut -d')' -f1 | while read link; do
    [ ! -f "$link" ] && echo "❌ Broken link in $f: $link"
  done
done
```

### Step 4.3: Final Documentation Review

- [ ] `docs/CLUSTER_SECURITY_OVERHAUL_2026.md` - Complete summary (5,000+ lines)
- [ ] `docs/2_how-to/setup/Registry_TLS_Complete_Setup.md` - TLS guide (600+ lines)
- [ ] `docs/2_how-to/setup/Node_Baseline_Consistency.md` - Baseline guide (800+ lines)
- [ ] `docs/2_how-to/setup/MCP_SOTA_Open_Source_Deployment.md` - MCP guide (600+ lines)
- [ ] `AGENTS.md` - Updated AI agent section
- [ ] `copilot-instructions.md` - Updated MCP router config
- [ ] `CHANGELOG.md` - All entries documented

---

## Parallel Workstreams

You can work on these simultaneously:

### Workstream A: Security (Phase 1)
- Registry TLS setup (blocking)
- Validation tests

### Workstream B: Baseline (Phase 2)
- Bootstrap script creation
- Consistency audit script
- Cron setup

### Workstream C: MCP (Phase 3)
- Create K8s manifests
- Build MCP server images (if needed)
- Document deployment

### Workstream D: Documentation
- Link verification
- README updates
- Final review

---

## Success Criteria

### Phase 1: Registry TLS ✅
- [ ] Script executes successfully
- [ ] All 7 nodes show "configured"
- [ ] Certificate valid for 365 days
- [ ] `kubectl get nodes` shows all Ready
- [ ] Image push/pull works with HTTPS

### Phase 2: Node Baseline ✅
- [ ] Bootstrap script works on at least 2 nodes
- [ ] Consistency audit runs without errors
- [ ] Cron job executes daily
- [ ] Audit reports accurate compliance status

### Phase 3: MCP Servers ✅
- [ ] All 6 MCP deployments show Running
- [ ] Router service accessible on 8200
- [ ] Health check returns 200 OK
- [ ] Filesystem and Fetch servers respond to test requests
- [ ] All 5 AI agents can reach router

### Phase 4: Documentation ✅
- [ ] All links verified (no 404s)
- [ ] README updated with new guides
- [ ] CHANGELOG complete for all phases
- [ ] No TODO or placeholder text remains

---

## Rollback Procedures

### If Registry TLS Setup Fails

```bash
# Re-run script (it's idempotent)
bash deploy/k3s/registry-tls-secure/setup-registry-tls.sh

# Check logs on individual node
ssh codeai@192.168.1.12 sudo systemctl status k3s
ssh codeai@192.168.1.12 sudo systemctl restart k3s
```

### If Node Baseline Breaks Something

```bash
# The bootstrap script is read-only for most operations
# Worst case: reinstall K3s on that node
ssh codeai@$NODE "curl -sfL https://get.k3s.io | sh -s - agent"
```

### If MCP Deployment Fails

```bash
# Remove MCP deployment
kubectl delete -k deploy/k3s/core/mcp-servers/

# Cluster unaffected (MCP is new, not replacing existing)
```

---

## Estimated Timeline

| Phase | Task | Duration | Week | Status |
|-------|------|----------|------|--------|
| 1 | Registry TLS execution | 10 min | This | ⏳ Ready |
| 1 | Registry TLS validation | 15 min | This | ⏳ Ready |
| 2 | Bootstrap script creation | 1 hour | Next | ⏳ Documented |
| 2 | Consistency audit setup | 1 hour | Next | ⏳ Documented |
| 2 | Cron integration | 30 min | Next | ⏳ Simple |
| 3 | MCP manifests creation | 2 hours | Next | ⏳ Documented |
| 3 | MCP deployment | 15 min | Next | ⏳ Ready |
| 3 | AI agent config | 30 min | Next | ⏳ Simple |
| 4 | Documentation review | 2 hours | This | ⏳ In progress |
| 4 | Final links/README | 1 hour | This | ⏳ Simple |

**Total Time Estimate:** ~10 hours (spread over 2 weeks)

---

## Checkpoints & Milestones

**Checkpoint 1 (This Week):**
- [ ] Registry TLS deployed successfully
- [ ] All documentation created and linked
- [ ] `CHANGELOG.md` complete

**Checkpoint 2 (Next Week):**
- [ ] Node bootstrap script working
- [ ] Consistency audits running daily
- [ ] MCP servers deployed to K3s

**Checkpoint 3 (End of Month):**
- [ ] All AI agents configured and tested
- [ ] Cluster baseline enforced via cron
- [ ] Zero manual node configuration required

---

## Support & Troubleshooting

See detailed troubleshooting in:
- Registry issues: `docs/2_how-to/setup/Registry_TLS_Complete_Setup.md#troubleshooting`
- Node baseline: `docs/2_how-to/setup/Node_Baseline_Consistency.md#troubleshooting`
- MCP deployment: `docs/2_how-to/setup/MCP_SOTA_Open_Source_Deployment.md#troubleshooting`

---

**Last Updated:** 2026-01-06  
**Next Review:** After Phase 1 completion  
**Owner:** Infrastructure team

