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
