#!/usr/bin/env bash
#
# Fluxibri + Claude Code Router bootstrapper
# Installs @musistudio/claude-code-router globally and writes a Fluxibri-aware config.
#

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "${SCRIPT_DIR}/../.." && pwd)"
EXAMPLE_CONFIG="${REPO_ROOT}/examples/claude-router/fluxibri-config.json"
CONFIG_DIR="${HOME}/.claude-code-router"
CONFIG_FILE="${CONFIG_DIR}/config.json"

COLOR_BLUE=$'\033[0;34m'
COLOR_GREEN=$'\033[0;32m'
COLOR_YELLOW=$'\033[1;33m'
COLOR_RED=$'\033[0;31m'
COLOR_RESET=$'\033[0m'

log()   { printf "${COLOR_BLUE}▶ %s${COLOR_RESET}\n" "$1"; }
ok()    { printf "${COLOR_GREEN}✔ %s${COLOR_RESET}\n" "$1"; }
warn()  { printf "${COLOR_YELLOW}⚠ %s${COLOR_RESET}\n" "$1" >&2; }
error() { printf "${COLOR_RED}✖ %s${COLOR_RESET}\n" "$1" >&2; }

require_cmd() {
  if ! command -v "$1" >/dev/null 2>&1; then
    error "Missing required command: $1"
    exit 1
  fi
}

trim_trailing_slash() {
  local value="$1"
  value="${value%/}"
  printf "%s" "$value"
}

read_env_var() {
  local key="$1"
  python3 - "$key" "${REPO_ROOT}/.env.local" "${REPO_ROOT}/.env" <<'PY'
import pathlib, sys

key = sys.argv[1]
files = [pathlib.Path(p) for p in sys.argv[2:] if p]

def normalize(val: str) -> str:
    val = val.split("#", 1)[0].strip()
    if len(val) >= 2 and val[0] == val[-1] and val[0] in ("'", '"'):
        return val[1:-1]
    return val

for path in files:
    if not path.is_file():
        continue
    for raw in path.read_text().splitlines():
        line = raw.strip()
        if not line or line.startswith("#") or "=" not in line:
            continue
        k, v = line.split("=", 1)
        if k.strip() != key:
            continue
        print(normalize(v), end="")
        sys.exit(0)
sys.exit(0)
PY
}

require_cmd npm
require_cmd jq
require_cmd python3

ensure_node_version() {
  local node_version node_major
  if ! command -v node >/dev/null 2>&1; then
    error "Node.js is required but was not found on PATH."
    exit 1
  fi

  node_version="$(node -v 2>/dev/null || true)"
  node_major="${node_version#v}"
  node_major="${node_major%%.*}"

  if [[ -z "$node_major" ]]; then
    error "Unable to determine Node.js version."
    exit 1
  fi

  if (( node_major >= 20 )); then
    return
  fi

  if [[ -s "$HOME/.nvm/nvm.sh" ]]; then
    export NVM_DIR="$HOME/.nvm"
    # shellcheck disable=SC1090
    source "$NVM_DIR/nvm.sh"
    if nvm ls 20 >/dev/null 2>&1; then
      nvm use --silent 20 >/dev/null 2>&1 || true
      node_version="$(node -v 2>/dev/null || true)"
      node_major="${node_version#v}"
      node_major="${node_major%%.*}"
    fi
  fi

  if (( node_major < 20 )); then
    error "Claude Code Router requires Node.js 20+. Current version: ${node_version}. Install/activate Node 20 (e.g. 'nvm install 20 && nvm use 20') and rerun."
    exit 1
  fi
}

ensure_node_version

log "Reading repository environment defaults (.env + .env.local)"

NPM_PREFIX="${NPM_CONFIG_PREFIX:-$HOME/.local/npm}"
mkdir -p "$NPM_PREFIX"
export NPM_CONFIG_PREFIX="$NPM_PREFIX"
export PATH="$NPM_PREFIX/bin:$PATH"

if ! command -v claude >/dev/null 2>&1; then
  warn "Claude Code CLI not detected. Install it with: npm install -g @anthropic-ai/claude-code"
fi

log "Installing/updating Claude Code Router"
npm install -g @musistudio/claude-code-router >/dev/null

if ! command -v ccr >/dev/null 2>&1; then
  error "Claude Code Router (ccr) binary not found after installation."
  exit 1
fi
CCR_VERSION="$(ccr version 2>/dev/null | head -n 1 || true)"
ok "Claude Code Router installed${CCR_VERSION:+: ${CCR_VERSION}}"

mkdir -p "$CONFIG_DIR"

if [[ -f "$CONFIG_FILE" ]]; then
  BACKUP_PATH="${CONFIG_FILE}.bak.$(date +%Y%m%d%H%M%S)"
  cp "$CONFIG_FILE" "$BACKUP_PATH"
  ok "Existing config backed up to ${BACKUP_PATH}"
fi

FLUXIBRI_ROUTER_HOST="${FLUXIBRI_ROUTER_HOST:-localhost}"
API_SERVER_PORT_VALUE="$(read_env_var API_SERVER_PORT)"
if [[ -z "$API_SERVER_PORT_VALUE" ]]; then
  API_SERVER_PORT_VALUE="8100"
fi
FLUXIBRI_ROUTER_PORT="${FLUXIBRI_ROUTER_PORT:-$API_SERVER_PORT_VALUE}"

resolve_fluxibri_openai_base() {
  local candidate=""

  if [[ -n "${FLUXIBRI_ROUTER_OPENAI_BASE_URL:-}" ]]; then
    candidate="${FLUXIBRI_ROUTER_OPENAI_BASE_URL}"
  fi

  if [[ -z "$candidate" ]]; then
    candidate="$(read_env_var OPENAI_API_BASE_URL)"
  fi

  if [[ -z "$candidate" ]]; then
    candidate="$(read_env_var KUBEAI_ENDPOINT)"
    if [[ -n "$candidate" ]]; then
      candidate="$(trim_trailing_slash "$candidate")"
      if [[ "$candidate" != */v1 && "$candidate" != */v1/* ]]; then
        candidate="${candidate}/openai/v1"
      fi
    fi
  fi

  if [[ -z "$candidate" ]]; then
    candidate="http://${FLUXIBRI_ROUTER_HOST}:${FLUXIBRI_ROUTER_PORT}/v1"
    warn "OPENAI_API_BASE_URL/KUBEAI_ENDPOINT not found; falling back to local API server (${candidate}). Set FLUXIBRI_ROUTER_OPENAI_BASE_URL or update .env for KubeAI deployments."
  fi

  printf "%s" "$candidate"
}

FLUXIBRI_OPENAI_BASE_URL="$(resolve_fluxibri_openai_base)"
FLUXIBRI_OPENAI_BASE_URL="$(trim_trailing_slash "$FLUXIBRI_OPENAI_BASE_URL")"
if [[ "$FLUXIBRI_OPENAI_BASE_URL" == */chat/completions ]]; then
  FLUXIBRI_CHAT_ENDPOINT="$FLUXIBRI_OPENAI_BASE_URL"
else
  FLUXIBRI_CHAT_ENDPOINT="${FLUXIBRI_OPENAI_BASE_URL}/chat/completions"
fi

OLLAMA_URL_VALUE="$(read_env_var OLLAMA_URL)"
OLLAMA_PORT_VALUE="$(read_env_var OLLAMA_PORT)"
if [[ -n "${FLUXIBRI_ROUTER_OLLAMA_URL:-}" ]]; then
  OLLAMA_BASE_URL_VALUE="$FLUXIBRI_ROUTER_OLLAMA_URL"
elif [[ -n "$OLLAMA_URL_VALUE" && "$OLLAMA_URL_VALUE" == http://localhost* ]]; then
  OLLAMA_BASE_URL_VALUE="$OLLAMA_URL_VALUE"
elif [[ -n "$OLLAMA_PORT_VALUE" ]]; then
  OLLAMA_BASE_URL_VALUE="http://localhost:${OLLAMA_PORT_VALUE}"
else
  OLLAMA_BASE_URL_VALUE="http://localhost:11434"
fi
OLLAMA_BASE_URL="$(trim_trailing_slash "$OLLAMA_BASE_URL_VALUE")"
OLLAMA_CHAT_ENDPOINT="${OLLAMA_BASE_URL}/v1/chat/completions"

FLUXIBRI_ROUTER_API_KEY="${FLUXIBRI_ROUTER_API_KEY:-}"
OPENROUTER_API_KEY="${OPENROUTER_API_KEY:-}"

if [[ -z "$OPENROUTER_API_KEY" ]]; then
  warn "OPENROUTER_API_KEY is not set. Cloud Anthropic tiers will be disabled until you export the key."
fi

TMP_FILE="$(mktemp)"

jq \
  --arg flux_url "$FLUXIBRI_CHAT_ENDPOINT" \
  --arg flux_key "$FLUXIBRI_ROUTER_API_KEY" \
  --arg openrouter_key "$OPENROUTER_API_KEY" \
  --arg ollama_url "$OLLAMA_CHAT_ENDPOINT" \
  '(.Providers[] | select(.name=="fluxibri") | .api_base_url) = $flux_url
   | (.Providers[] | select(.name=="fluxibri") | .api_key) = $flux_key
   | (.Providers[] | select(.name=="openrouter") | .api_key) = $openrouter_key
   | (.Providers[] | select(.name=="ollama") | .api_base_url) = $ollama_url' \
  "$EXAMPLE_CONFIG" > "$TMP_FILE"

mv "$TMP_FILE" "$CONFIG_FILE"
ok "Claude Code Router config written to ${CONFIG_FILE}"

if [[ ":$PATH:" != *":$NPM_PREFIX/bin:"* ]]; then
  warn "Add ${NPM_PREFIX}/bin to your PATH to use claude/ccr outside this script."
fi

cat <<EOF

${COLOR_GREEN}Next steps:${COLOR_RESET}
  1. Ensure the KubeAI/OpenAI endpoint (${FLUXIBRI_OPENAI_BASE_URL}) is reachable (Traefik / kubeai gateway or override).
  2. Authenticate Claude Code if needed: claude /login
  3. Launch Claude Code through the router: ccr code
  4. Inside Claude Code, switch models with /model fluxibri,llmd-coding or /model openrouter,anthropic/claude-sonnet-4.5
  5. Restart the router after config changes: ccr restart

Tip: export OPENROUTER_API_KEY=<token> (and FLUXIBRI_ROUTER_OPENAI_BASE_URL for non-standard clusters) before running this script to enable remote Claude tiers.
EOF
