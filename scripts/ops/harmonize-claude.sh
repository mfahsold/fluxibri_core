#!/usr/bin/env bash
# scripts/ops/harmonize-claude.sh
# Syncs native claude-local alias + MCP settings to all cluster nodes.
# Replaces: scripts/ops/cluster-harmonize.sh (Home Isolation + Nginx pattern)
#
# After running: use 'source ~/.bashrc' on each node, then 'claude-local'.
# Options:
#   --check: dry-run, report planned changes without modifying nodes

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
CORE_DIR="$(cd "$SCRIPT_DIR/../.." && pwd)"

source "$CORE_DIR/scripts/config/cluster_hosts.sh"
NODES=("${HOSTS_CONFIG[@]}")

CHECK_ONLY=false

usage() {
  cat <<'EOF'
Usage: harmonize-claude.sh [--full] [--check]

Modes:
  --full           Apply canonical harmonization (default)

Options:
  --check          Dry-run mode, reports drift without mutating remote files
EOF
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --full)
      shift
      ;;
    --check)
      CHECK_ONLY=true
      shift
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    *)
      echo "Unknown option: $1" >&2
      usage
      exit 1
      ;;
  esac
done

# LiteLLM is the single inference backend — in-cluster DNS
LITELLM_URL="http://litellm.llama-box-system.svc.cluster.local:4000"
SSH_OPTS=(-o BatchMode=yes -o ConnectTimeout=5 -o ServerAliveInterval=8 -o ServerAliveCountMax=2)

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

TERMINAL_PROFILE=$(cat <<'EOF'
# Fluxibri terminal profile (managed by scripts/ops/harmonize-claude.sh)

# Better history behavior for iterative debugging
export HISTCONTROL=ignoreboth:erasedups
export HISTSIZE=20000
export HISTFILESIZE=40000
shopt -s histappend cmdhist checkwinsize

# Better defaults for CLI tools in remote shells
export LESS='-FRX'
export KUBECTL_PAGER=''

# Fast kubectl helpers
alias k='kubectl'
alias kgp='kubectl get pods -A -o wide'
alias kgs='kubectl get svc -A'
alias kgn='kubectl get nodes -o wide'
alias kdp='kubectl describe pod'
alias klog='kubectl logs -f'

# Quality-of-life color defaults
alias grep='grep --color=auto'
alias ls='ls --color=auto'
EOF
)

echo "🚀 Claude Native Harmonization starting..."
echo "   Backend: $LITELLM_URL"
echo "   Mode: full"
echo "   Dry-run: $CHECK_ONLY"

for NODE_DATA in "${NODES[@]}"; do
    IFS="|" read -r ROLE HOST IP USER <<< "$NODE_DATA"
    echo ""
    echo "--- Node: $HOST ($IP) as $USER ---"

    if ! nc -z -w 2 "$IP" 22 > /dev/null 2>&1; then
        echo "⚠️  Unreachable, skipping."
        continue
    fi

    # 1. Write MCP config to ~/.claude/settings.json
    if [[ "$CHECK_ONLY" == true ]]; then
      echo "  -> Checking ~/.claude/settings.json (MCP servers)..."
      ssh "${SSH_OPTS[@]}" "${USER}@${IP}" "if [ -f ~/.claude/settings.json ]; then echo '     status: present'; else echo '     status: missing (would create)'; fi"
    else
      echo "  -> Syncing ~/.claude/settings.json (MCP servers)..."
      ssh "${SSH_OPTS[@]}" "${USER}@${IP}" "mkdir -p ~/.claude && cat > ~/.claude/settings.json" <<< "$MCP_SETTINGS"
    fi

    # 2. Install terminal profile and source it from ~/.bashrc (idempotent)
    if [[ "$CHECK_ONLY" == true ]]; then
      echo "  -> Checking terminal profile drift..."
      ssh "${SSH_OPTS[@]}" "${USER}@${IP}" bash <<'REMOTE'
if [ -f ~/.fluxibri-terminal.sh ]; then
  echo '     terminal-profile: present'
else
  echo '     terminal-profile: missing (would create)'
fi
if grep -qF '# Fluxibri terminal profile' ~/.bashrc; then
  echo '     bashrc-loader: present'
else
  echo '     bashrc-loader: missing (would add)'
fi
REMOTE
    else
      echo "  -> Harmonizing terminal profile..."
      ssh "${SSH_OPTS[@]}" "${USER}@${IP}" "cat > ~/.fluxibri-terminal.sh" <<< "$TERMINAL_PROFILE"
      ssh "${SSH_OPTS[@]}" "${USER}@${IP}" bash <<'REMOTE'
if ! grep -qF '# Fluxibri terminal profile' ~/.bashrc; then
  {
    echo ''
    echo '# Fluxibri terminal profile'
    echo '[ -f ~/.fluxibri-terminal.sh ] && source ~/.fluxibri-terminal.sh'
  } >> ~/.bashrc
fi
REMOTE
    fi

    # 3. Add claude-local alias (idempotent)
    if [[ "$CHECK_ONLY" == true ]]; then
      echo "  -> Checking claude-local alias..."
      ssh "${SSH_OPTS[@]}" "${USER}@${IP}" "if grep -qF 'alias claude-local=' ~/.bashrc; then echo '     alias: present'; else echo '     alias: missing (would add)'; fi"
    else
      echo "  -> Configuring claude-local alias..."
      ALIAS_LINE="alias claude-local='ANTHROPIC_BASE_URL=${LITELLM_URL} ANTHROPIC_API_KEY=sk-no-key-required claude'"
      ssh "${SSH_OPTS[@]}" "${USER}@${IP}" "grep -qF 'claude-local' ~/.bashrc || echo '$ALIAS_LINE' >> ~/.bashrc"
    fi

    # 4. Remove old claude-cluster artifacts
    if [[ "$CHECK_ONLY" == true ]]; then
      echo "  -> Checking legacy claude-cluster artifacts..."
      ssh "${SSH_OPTS[@]}" "${USER}@${IP}" bash <<'REMOTE'
if [ -f ~/bin/claude-cluster ]; then
  echo '     ~/bin/claude-cluster: present (would remove)'
else
  echo '     ~/bin/claude-cluster: absent'
fi
if grep -q 'alias claude-cluster' ~/.bashrc; then
  echo '     alias claude-cluster: present (would remove)'
else
  echo '     alias claude-cluster: absent'
fi
if grep -q 'claude\.fluxibri\.lan' /etc/hosts 2>/dev/null; then
  echo '     /etc/hosts claude.fluxibri.lan: present (would remove)'
else
  echo '     /etc/hosts claude.fluxibri.lan: absent'
fi
REMOTE
    else
      echo "  -> Removing claude-cluster artifacts..."
      ssh "${SSH_OPTS[@]}" "${USER}@${IP}" bash <<'REMOTE'
        rm -f ~/bin/claude-cluster
        sed -i '/alias claude-cluster/d' ~/.bashrc
        sudo sed -i '/claude\.fluxibri\.lan/d' /etc/hosts 2>/dev/null || true
        # ~/.claude-cluster/ preserved intentionally — may contain session history.
        # Remove manually if no longer needed: rm -rf ~/.claude-cluster
REMOTE
    fi

    echo "  ✅ Done."
done

echo ""
if [[ "$CHECK_ONLY" == true ]]; then
  echo "✅ Dry-run complete. No remote files were modified."
else
  echo "🎉 Harmonization complete!"
  echo "   On each node: run 'source ~/.bashrc', then use 'claude-local'."
fi
echo "   Default 'claude' still uses Claude Max (api.anthropic.com)."
