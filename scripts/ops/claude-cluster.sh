#!/bin/bash

# Configuration for Fluxibri Claude Cluster Gateway
export ANTHROPIC_BASE_URL="http://claude.fluxibri.lan"
export CLAUDE_BASE_URL="http://claude.fluxibri.lan"
export ANTHROPIC_API_KEY="sk-ant-api-v1-fluxibri-ccr-token"

# Map high-level tiers to cluster model IDs
case "${1:-eco}" in
    eco) ANTHROPIC_MODEL="claude-3-haiku-20240307" ;;
    perf) ANTHROPIC_MODEL="claude-3-5-sonnet-20241022" ;;
    heavy) ANTHROPIC_MODEL="claude-3-opus-20240229" ;;
    *) ANTHROPIC_MODEL="${1:-claude-3-5-sonnet-20241022}" ;;
esac
shift # Remove the model name from args if it was provided

# Use a separate home directory for cluster mode to avoid auth conflicts with Claude Pro
CLUSTER_HOME="$HOME/.claude-cluster"
mkdir -p "$CLUSTER_HOME/.claude"

# Preserve Kubeconfig for kubectl based tools
mkdir -p "$CLUSTER_HOME/.kube"
if [ -f "$HOME/.kube/config" ] && [ ! -L "$CLUSTER_HOME/.kube/config" ]; then
    rm -rf "$CLUSTER_HOME/.kube/config"
    ln -s "$HOME/.kube/config" "$CLUSTER_HOME/.kube/config"
fi

# Preserve/Symlink essentials from real home to avoid "Unknown skill" errors
# Force clean symlinks for cluster mode
rm -rf "$CLUSTER_HOME/.claude/plugins"
if [ -d "$HOME/.claude/plugins" ]; then
    ln -s "$HOME/.claude/plugins" "$CLUSTER_HOME/.claude/plugins"
fi

# Link ONLY configuration, but ISOLATE project state and history
# We intentionally EXCLUDE: projects, file-history, session-env, shell-snapshots from syncing
# This prevents specific local sessions (with 20k+ tokens) from crashing the 32k context of local models.
for item in last-work-dir.json ide; do
    if [ ! -L "$CLUSTER_HOME/.claude/$item" ] && [ -e "$HOME/.claude/$item" ]; then
        rm -rf "$CLUSTER_HOME/.claude/$item"
        ln -s "$HOME/.claude/$item" "$CLUSTER_HOME/.claude/$item"
    fi
done

# Explicitly UNLINK history and project items if they exist as symlinks to enforce isolation
for item in projects file-history session-env shell-snapshots; do
    if [ -L "$CLUSTER_HOME/.claude/$item" ]; then
        echo "🧹 Auto-cleaning entangled history for $item (Optimized for Local LLMs)"
        rm "$CLUSTER_HOME/.claude/$item"
    fi
done

# Copy settings if they exist to preserve non-auth config (unsets credentials)
if [ -f "$HOME/.claude/settings.json" ] && [ ! -f "$CLUSTER_HOME/.claude/settings.json" ]; then
    cp "$HOME/.claude/settings.json" "$CLUSTER_HOME/.claude/settings.json"
fi

# Configure MCP Servers for the Cluster
# SOTA 2026: Fetch centralized config from Cluster ConfigMap if possible
# This ensures all clients on all nodes are in sync automatically.
if command -v kubectl >/dev/null 2>&1; then
    MCP_JSON=$(kubectl get configmap claude-cluster-mcp-config -n fluxibri-apps -o jsonpath='{.data.mcp-config\.json}' 2>/dev/null)
    if [ -n "$MCP_JSON" ]; then
        # Filter out the filesystem tool if we are running locally to allow Claude CLI's native local file access.
        # Running filesystem tools via kubectl exec points to the cluster node's filesystem, not the local workspace.
        if command -v python3 >/dev/null 2>&1; then
            echo "$MCP_JSON" | python3 -c "import json, sys; 
data = json.loads(sys.stdin.read())
if 'mcpServers' in data and 'fluxibri-filesystem' in data['mcpServers']:
    del data['mcpServers']['fluxibri-filesystem']
print(json.dumps(data))" > "$CLUSTER_HOME/.claude/config.json"
        else
            echo "$MCP_JSON" > "$CLUSTER_HOME/.claude/config.json"
        fi
        echo "✅ MCP configuration synced from cluster (Filtered: Local FS tools prioritised)"
    else
        echo "⚠️  Could not fetch cluster MCP config, using local fallback"
        # Fallback to local hardcoded if cluster is unreachable
        echo '{"mcpServers":{}}' > "$CLUSTER_HOME/.claude/config.json"
    fi
fi

# Fetch MCP config for merging into .claude.json
export MCP_CONFIG=$(cat "$CLUSTER_HOME/.claude/config.json")

# Unset conflicting tokens and set cluster environment
unset ANTHROPIC_SESSION_TOKEN

echo "✅ Claude CLI configured for Fluxibri Cluster Gateway"
echo "Target: $ANTHROPIC_BASE_URL (Tier Hijacking ACTIVE)"
echo "Tools: MCP Cluster Servers (fetch, git, searxng) integrated."

# Force Console API configuration for cluster mode to bypass login selection
# We inject the base URL into the config as well just in case the env var is ignored
# We also merge the MCP config here as some versions prefer it in .claude.json
echo "{\"hasCompletedOnboarding\": true, \"api\": \"console\", \"hasAcceptedTOS\": true, \"apiBaseUrl\": \"$ANTHROPIC_BASE_URL\", \"model\": \"$ANTHROPIC_MODEL\"}" > "$CLUSTER_HOME/.claude.json"

# Use python to merge the JSONs if possible, else just overwrite with a combined version
# This ensures that tools are available in both config.json and .claude.json for compatibility
if command -v python3 >/dev/null 2>&1; then
    python3 -c "import json, os; 
try:
    c1_path = os.path.expanduser('$CLUSTER_HOME/.claude.json')
    c1 = json.load(open(c1_path))
    c2 = json.loads(os.environ.get('MCP_CONFIG', '{}'))
    c1.update(c2)
    with open(c1_path, 'w') as f: json.dump(c1, f)
except Exception as e: print(f'Warning: JSON merge failed: {e}')" 
fi

# Visual cleanup - do NOT create a local .mcp.json to avoid cross-talk between parallel VS Code windows
# The global config in $CLUSTER_HOME/.claude/config.json is enough.
rm -f "$PWD/.mcp.json"

# Run claude with isolated HOME
if [ "$#" -gt 0 ]; then
    env HOME="$CLUSTER_HOME" ANTHROPIC_BASE_URL="$ANTHROPIC_BASE_URL" CLAUDE_BASE_URL="$CLAUDE_BASE_URL" claude "$@"
else
    env HOME="$CLUSTER_HOME" ANTHROPIC_BASE_URL="$ANTHROPIC_BASE_URL" CLAUDE_BASE_URL="$CLAUDE_BASE_URL" claude
fi
