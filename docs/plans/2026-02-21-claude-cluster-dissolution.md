# Claude Cluster Dissolution — Implementation Plan

> **For Claude:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task.

**Goal:** Remove the Nginx model-ID-hijacking proxy and Home Isolation pattern; replace with a single `claude-local` alias pointing directly at LiteLLM.

**Architecture:** `claude` stays on Claude Max (api.anthropic.com). `claude-local` sets `ANTHROPIC_BASE_URL` to LiteLLM and launches Claude Code normally. No proxy, no separate home directory, no SSH-synced wrapper scripts. MCP config moves to native `~/.claude/settings.json`.

**Tech Stack:** bash, kubectl, kustomize, SSH (for node harmonization)

**Design Doc:** `docs/plans/2026-02-21-claude-cluster-dissolution-design.md`

---

## Task 1: Remove claude-router from the live cluster

**Files:**
- None changed yet — this is a live kubectl operation

**Step 1: Delete the claude-router K8s resources**

```bash
kubectl delete -k deploy/k3s/apps/claude-router/
```

Expected output:
```
configmap "claude-router-nginx-config" deleted
deployment.apps "claude-router" deleted
service "claude-router" deleted
ingress.networking.k8s.io "claude-router-ingress" deleted
```

**Step 2: Delete the MCP ConfigMap**

```bash
kubectl delete configmap claude-cluster-mcp-config -n fluxibri-apps --ignore-not-found
```

**Step 3: Delete the now-empty namespace**

```bash
kubectl delete namespace fluxibri-apps --ignore-not-found
```

**Step 4: Verify**

```bash
kubectl get all -n fluxibri-apps 2>&1
# Expected: "No resources found" or "Error from server (NotFound)"
```

---

## Task 2: Remove claude-router from Git

**Files:**
- Delete: `deploy/k3s/apps/claude-router/` (entire directory)
- Delete: `deploy/k3s/apps/claude-cluster-mcp-config-optimized.yaml`
- Modify: `deploy/k3s/apps/kustomization.yaml`

**Step 1: Remove the directories and file**

```bash
rm -rf /home/codeai/fluxibri_core/deploy/k3s/apps/claude-router
rm /home/codeai/fluxibri_core/deploy/k3s/apps/claude-cluster-mcp-config-optimized.yaml
```

**Step 2: Update apps/kustomization.yaml**

Current content at `deploy/k3s/apps/kustomization.yaml`:
```yaml
resources:
  - shared-storage
  - open-webui
  - n8n
  - search
  - comfyui
  - montage-ai
  - claude-router        # ← remove this line
  - visual-chess-opener
```

Remove the `- claude-router` line. Result:
```yaml
apiVersion: kustomize.config.k8s.io/v1beta1
kind: Kustomization

resources:
  - shared-storage
  - open-webui
  - n8n
  - search
  - comfyui
  - montage-ai
  - visual-chess-opener
```

**Step 3: Verify kustomize still validates**

```bash
kubectl apply --dry-run=client -k deploy/k3s/apps/ 2>&1 | tail -5
# Expected: no errors, no claude-router resources mentioned
```

**Step 4: Commit**

```bash
git add deploy/k3s/apps/
git commit -m "feat(cluster): remove claude-router nginx proxy (dissolved)"
```

---

## Task 3: Create harmonize-claude.sh (replaces cluster-harmonize.sh)

**Files:**
- Create: `scripts/ops/harmonize-claude.sh`

**Step 1: Write the new script**

Create `scripts/ops/harmonize-claude.sh` with this content:

```bash
#!/bin/bash
# scripts/ops/harmonize-claude.sh
# Syncs native claude-local alias + MCP settings to all cluster nodes.
# Replaces: scripts/ops/cluster-harmonize.sh (Home Isolation + Nginx pattern)
#
# After running: use 'source ~/.bashrc' on each node, then 'claude-local'.

set -e

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
CORE_DIR="$(cd "$SCRIPT_DIR/../.." && pwd)"

source "$CORE_DIR/scripts/config/cluster_hosts.sh"
NODES=("${HOSTS_CONFIG[@]}")

# LiteLLM is the single inference backend — in-cluster DNS
LITELLM_URL="http://litellm.llama-box-system.svc.cluster.local:4000"

# MCP config: same on all nodes (kubectl exec → cluster pods)
MCP_SETTINGS=$(cat <<'EOF'
{
  "mcpServers": {
    "fluxibri-memory": {
      "type": "sse",
      "url": "http://mcp-memory.default.svc.cluster.local/sse"
    },
    "fluxibri-fetch": {
      "command": "kubectl",
      "args": ["exec", "-i", "deployment/mcp-fetch", "-n", "default", "--", "python", "-m", "mcp_server_fetch"]
    },
    "fluxibri-git": {
      "command": "kubectl",
      "args": ["exec", "-i", "deployment/mcp-git", "-n", "default", "--", "python", "-m", "mcp_server_git"]
    },
    "fluxibri-searxng": {
      "command": "kubectl",
      "args": ["exec", "-i", "deployment/mcp-searxng", "-n", "search", "--", "/app/fluxibri", "mcp", "server", "searxng"]
    }
  }
}
EOF
)

echo "🚀 Claude Native Harmonization starting..."
echo "   Backend: $LITELLM_URL"

for NODE_DATA in "${NODES[@]}"; do
    IFS="|" read -r ROLE HOST IP USER <<< "$NODE_DATA"
    echo ""
    echo "--- Node: $HOST ($IP) as $USER ---"

    if ! nc -z -w 2 "$IP" 22 > /dev/null 2>&1; then
        echo "⚠️  Unreachable, skipping."
        continue
    fi

    # 1. Write MCP config to ~/.claude/settings.json
    echo "  -> Syncing ~/.claude/settings.json (MCP servers)..."
    ssh "${USER}@${IP}" "mkdir -p ~/.claude && cat > ~/.claude/settings.json" <<< "$MCP_SETTINGS"

    # 2. Add claude-local alias (idempotent)
    echo "  -> Configuring claude-local alias..."
    ALIAS_LINE="alias claude-local='ANTHROPIC_BASE_URL=${LITELLM_URL} ANTHROPIC_API_KEY=sk-no-key-required claude'"
    ssh "${USER}@${IP}" "grep -qF 'claude-local' ~/.bashrc || echo '$ALIAS_LINE' >> ~/.bashrc"

    # 3. Remove old claude-cluster artifacts
    echo "  -> Removing claude-cluster artifacts..."
    ssh "${USER}@${IP}" bash <<'REMOTE'
        rm -f ~/bin/claude-cluster
        sed -i '/alias claude-cluster/d' ~/.bashrc
        sudo sed -i '/claude\.fluxibri\.lan/d' /etc/hosts 2>/dev/null || true
        # ~/.claude-cluster/ preserved intentionally — may contain session history.
        # Remove manually if no longer needed: rm -rf ~/.claude-cluster
REMOTE

    echo "  ✅ Done."
done

echo ""
echo "🎉 Harmonization complete!"
echo "   On each node: run 'source ~/.bashrc', then use 'claude-local'."
echo "   Default 'claude' still uses Claude Max (api.anthropic.com)."
```

**Step 2: Make executable**

```bash
chmod +x scripts/ops/harmonize-claude.sh
```

**Step 3: Commit**

```bash
git add scripts/ops/harmonize-claude.sh
git commit -m "feat(ops): add harmonize-claude.sh (native alias + MCP sync)"
```

---

## Task 4: Remove claude-cluster.sh

**Files:**
- Delete: `scripts/ops/claude-cluster.sh`

**Step 1: Delete the old wrapper**

```bash
rm scripts/ops/claude-cluster.sh
```

**Step 2: Commit**

```bash
git add scripts/ops/claude-cluster.sh
git commit -m "feat(ops): remove claude-cluster.sh (replaced by harmonize-claude.sh alias)"
```

---

## Task 5: Update CLAUDE.md

**Files:**
- Modify: `CLAUDE.md`

**Step 1: Replace the "Claude CLI Cluster Mode Reference" section**

Replace the entire section at the top of `CLAUDE.md` (lines 1–19, the cluster mode table and notes) with:

```markdown
## Claude CLI — Local Inference Reference

`claude` uses Claude Max (api.anthropic.com) by default.
`claude-local` routes to the Fluxibri LiteLLM proxy for local/cluster inference.

### Local Model Tiers

| Short ID | Backend | Tier | Purpose |
| :--- | :--- | :--- | :--- |
| **`eco`** | Local 0.5B (Qwen) | Eco | Fast verification, simple edits. |
| **`perf`** | Local 2B-VL (Qwen) | Performance | Coding, vision-capable reasoning. |
| **`heavy`** | Distributed 32B (Qwen) | High Reasoning | Architecture, complex logic. |

**Usage:**
```bash
# Default: Claude Max
claude

# Local cluster inference
claude-local
claude-local --model eco   # explicit tier
```

> **Setup:** Run `scripts/ops/harmonize-claude.sh` to install the alias on all nodes.
> The alias sets `ANTHROPIC_BASE_URL=http://litellm.llama-box-system.svc.cluster.local:4000`.
```

Also update the "Codebase Architecture Overview" section — remove line 3 about the Claude Cluster Gateway:

```markdown
### Main Components

1. **CLI Tool (`cmd/fluxibri`)**: The main command-line interface for cluster and inference management.
2. **Orchestrator (`pkg/orchestrator`)**: Core query processing and worker orchestration engine.
3. **Energy Management (`pkg/energy`)**: energy-aware scheduling profiles (Eco, Balanced, Performance).
```

**Step 2: Verify no remaining references to `claude-cluster.sh` or `claude.fluxibri.lan`**

```bash
grep -n "claude-cluster\|claude\.fluxibri\.lan\|Home Isolation" CLAUDE.md
# Expected: no output
```

**Step 3: Commit**

```bash
git add CLAUDE.md
git commit -m "docs(claude-md): update to native claude-local alias pattern"
```

---

## Task 6: Update AGENTS.md

**Files:**
- Modify: `AGENTS.md`

**Step 1: Find and replace the Claude Cluster Architecture section**

In `AGENTS.md`, find the section titled "Claude Cluster Architecture (SOTA 2026)" (around line 423–448) and replace it with:

```markdown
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
```

Also update the "LLM Inference Stack" bullet in the project vision:

Old:
```
* **Claude CLI Integration** - Official Anthropic CLI natively hijacking via Nginx/LiteLLM.
```

New:
```
* **Claude CLI Integration** - Native `ANTHROPIC_BASE_URL` alias (`claude-local`) pointing to LiteLLM. No proxy layer.
```

**Step 2: Commit**

```bash
git add AGENTS.md
git commit -m "docs(agents): update Claude integration to native alias pattern"
```

---

## Task 7: Archive Claude_Cluster_Guide.md

**Files:**
- Move: `docs/2_how-to/dev/Claude_Cluster_Guide.md` → `docs/7_archive/claude-cluster-guide-2026-02-21.md`

**Step 1: Move to archive**

```bash
mv docs/2_how-to/dev/Claude_Cluster_Guide.md \
   docs/7_archive/claude-cluster-guide-2026-02-21.md
```

**Step 2: Add archive notice at top of archived file**

Add these lines at the top of `docs/7_archive/claude-cluster-guide-2026-02-21.md`:

```markdown
> **ARCHIVED 2026-02-21** — The claude-cluster/claude-pro split has been dissolved.
> See `CLAUDE.md` for the current `claude-local` alias approach.

---
```

**Step 3: Commit**

```bash
git add docs/2_how-to/dev/Claude_Cluster_Guide.md \
        docs/7_archive/claude-cluster-guide-2026-02-21.md
git commit -m "docs: archive Claude_Cluster_Guide (replaced by native alias)"
```

---

## Task 8: Update Service_Endpoints.md

**Files:**
- Modify: `docs/3_reference/Service_Endpoints.md`

**Step 1: Remove fluxibri-apps namespace entry from the Namespaces table**

Find in the Kubernetes Namespaces table:
```
| `fluxibri-apps` | Claude Code Router (CCR) |
```
Delete this row entirely.

**Step 2: Verify no remaining `claude-router` or `claude.fluxibri.lan` references**

```bash
grep -n "claude-router\|claude\.fluxibri\.lan\|fluxibri-apps\|CCR" \
    docs/3_reference/Service_Endpoints.md
# Expected: no output
```

**Step 3: Update the `updated` front-matter date**

Change:
```yaml
updated: 2026-02-11
```
To:
```yaml
updated: 2026-02-21
```

**Step 4: Commit**

```bash
git add docs/3_reference/Service_Endpoints.md
git commit -m "docs(endpoints): remove claude-router / fluxibri-apps (dissolved)"
```

---

## Task 9: Run harmonize on available nodes

**Files:** None — this is a live operation

**Step 1: Run the new harmonize script**

With only the control plane + 2 laptops available:

```bash
bash scripts/ops/harmonize-claude.sh
```

Expected output per reachable node:
```
--- Node: raspillm8850 (192.168.1.12) as codeai ---
  -> Syncing ~/.claude/settings.json (MCP servers)...
  -> Configuring claude-local alias...
  -> Removing claude-cluster artifacts...
  ✅ Done.
```

Unreachable nodes (offline) will print `⚠️  Unreachable, skipping.` — run again when they come back online.

**Step 2: Verify on control plane**

```bash
ssh codeai@192.168.1.12 'source ~/.bashrc && type claude-local'
# Expected: claude-local is an alias for 'ANTHROPIC_BASE_URL=http://litellm... claude'

ssh codeai@192.168.1.12 'cat ~/.claude/settings.json | python3 -m json.tool | head -5'
# Expected: valid JSON with mcpServers block

ssh codeai@192.168.1.12 'grep claude-cluster ~/.bashrc; echo exit:$?'
# Expected: "exit:1" (no claude-cluster alias remains)

ssh codeai@192.168.1.12 'grep claude.fluxibri.lan /etc/hosts; echo exit:$?'
# Expected: "exit:1" (no hosts entry)
```

---

## Task 10: Update CHANGELOG.md + final commit

**Files:**
- Modify: `CHANGELOG.md`

**Step 1: Add entry under [Unreleased]**

Add to the top of the Unreleased section:

```markdown
### Removed
- `claude-router` Nginx proxy (K8s Deployment/Service/Ingress in `fluxibri-apps`)
- `deploy/k3s/apps/claude-cluster-mcp-config-optimized.yaml` ConfigMap
- `scripts/ops/claude-cluster.sh` wrapper script (Home Isolation pattern)
- `fluxibri-apps` namespace

### Added
- `scripts/ops/harmonize-claude.sh` — lean node sync for `claude-local` alias + MCP settings

### Changed
- Claude CLI local inference: `claude-cluster` alias → `claude-local` (native `ANTHROPIC_BASE_URL`)
- MCP config: cluster ConfigMap pull → `~/.claude/settings.json` (synced by harmonize script)
- `CLAUDE.md`, `AGENTS.md`, `docs/3_reference/Service_Endpoints.md` updated to reflect new pattern
- Archived `docs/2_how-to/dev/Claude_Cluster_Guide.md`
```

**Step 2: Final commit**

```bash
git add CHANGELOG.md
git commit -m "feat(cluster): dissolve claude-cluster/claude-pro split — native claude-local alias

BREAKING: claude-cluster alias removed. Use 'claude-local' instead.
Run 'source ~/.bashrc' after harmonize-claude.sh to activate the new alias.

- Removes Nginx model-ID-hijacking proxy (claude-router)
- Removes Home Isolation pattern (~/.claude-cluster)
- Adds lean harmonize-claude.sh for node sync
- MCP config now in ~/.claude/settings.json (native)
- Default 'claude' unchanged (Claude Max / api.anthropic.com)"
```

---

## Validation Checklist

```bash
# 1. No claude-router in cluster
kubectl get all -n fluxibri-apps 2>&1
# → Error or "No resources found"

# 2. claude-router not in kustomize
kubectl apply --dry-run=client -k deploy/k3s/apps/ 2>&1 | grep claude-router
# → no output

# 3. Alias works on reachable nodes
ssh codeai@192.168.1.12 'source ~/.bashrc && alias | grep claude'
# → claude-local='ANTHROPIC_BASE_URL=... claude'
# → no claude-cluster alias

# 4. Default claude is untouched
which claude && claude --version
# → still resolves to claude binary, no ANTHROPIC_BASE_URL override in default shell

# 5. No stale references in docs
grep -r "claude-cluster\|claude\.fluxibri\.lan\|Home Isolation\|fluxibri-apps" \
    CLAUDE.md AGENTS.md docs/3_reference/ --include="*.md"
# → no output (only archive files allowed)
```
