# Dev Startup
### scripts/fluxi.sh
```bash
#!/usr/bin/env bash
# fluxi.sh - wrapper to build/start or stop the Fluxibri stack
set -euo pipefail
cd "$(dirname "$0")/.."

# Load environment variables
if [[ -f .env ]]; then
  set -o allexport; source .env; set +o allexport
fi

# Detect Docker Compose
if ! docker compose version &>/dev/null; then
  if command -v docker-compose &>/dev/null; then
    alias docker\ compose='docker-compose'
  else
    echo "❌ docker compose or docker-compose not found" >&2
    exit 1
  fi
fi

usage() {
  cat <<EOF
Usage: $(basename "$0") up|build|down|deinstall|env-info [options]
  up        Start services (no build)
  build     Build images, then start
  down      Stop services and clean up
  deinstall Remove all caches and reset Docker
  env-info  Print environment information
Options:
  -v|--verbose  Keep verbose output for cleanup
EOF
}

cmd=${1:-}
case "$cmd" in
  up|build|down|deinstall|env-info) shift ;; *) usage >&2; exit 1 ;;
esac

VERBOSE=1
RESET_REPO=0
args=()

# Parse flags
while [[ $# -gt 0 ]]; do
  case "$1" in
    -v|--verbose) VERBOSE=1 ;;  
    --prune-builder|--prune-volumes|--reset-repo|-f)
      args+=("$1") ;;  
    --reset-repo) RESET_REPO=1 ;;  
    -h|--help) usage; exit 0 ;;
    *) args+=("$1") ;;
  esac
  shift
done

[[ $VERBOSE -eq 1 ]] && set -x

case "$cmd" in
  env-info)
    bash scripts/collect_env_info.sh
    ;;
  down|deinstall)
    GOTOOLCHAIN=local go run ./cmd/cleanup_env --force --skip-prune ${args[@]}
    [[ $RESET_REPO -eq 1 ]] && {
      bash scripts/reset_repo_keep_models.sh ${args[@]}
    }
    [[ $cmd == deinstall ]] && rm -rf logs registry-data redis_data .buildx-cache
    ;;
  up)
    trap 'bash "$0" down -v' ERR INT
    bash scripts/run_everything.sh -v ${args[@]}
    ;;
  build)
    bash scripts/build_everything.sh -v
    exec "$0" up -v
    ;;
esac
```  