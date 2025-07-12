#!/usr/bin/env bash
# -----------------------------------------------------------------------------
#  setup_buildx_builder.sh – create or extend a Buildx builder
#  HOME defaults to /root when unset and is exported so caching works in minimal environments
# -----------------------------------------------------------------------------
set -uo pipefail; shopt -s inherit_errexit 2>/dev/null || true
_self="${BASH_SOURCE[0]}"; _sourced=0; [[ $_self != "$0" ]] && _sourced=1
: "${HOME:=/root}"
export HOME
: "${CACHE_DIR:=$HOME/.cache/fluxibri/buildx}"
if [[ -z "$CACHE_DIR" ]]; then
  echo "✗ CACHE_DIR is empty" >&2
  exit 1
fi
if [[ "$CACHE_DIR" =~ [^A-Za-z0-9._\/-] ]]; then
  echo "✗ CACHE_DIR contains invalid characters: '$CACHE_DIR'" >&2
  exit 1
fi
mkdir -p "$CACHE_DIR"
trap 'rc=$?;
      [[ $rc -ne 0 ]] && echo "🚨 buildx-setup failed (rc=$rc) @ ${_self}:${LINENO}" >&2;
      [[ $_sourced -eq 1 ]] && return $rc || exit $rc' ERR

BUILDER="llmbuilder"; NODES_FILE="infra/nodes.yaml"; DRY=0; VERBOSE=0
while [[ $# -gt 0 ]]; do
  case $1 in
    --builder) BUILDER=$2; shift ;;
    --nodes)   NODES_FILE=$2; shift ;;
    --dry-run) DRY=1 ;;
    --verbose) VERBOSE=1 ;;
    -h|--help) sed -n '1,/^# ----------------------------------------------------------------------------/p' "$_self"; exit 0 ;;
    *) echo "❓ unknown option $1"; exit 1 ;;
  esac; shift
done
[[ $VERBOSE -eq 1 ]] && set -x
_run(){ (( DRY )) && echo "+ $*" || eval "$*"; }

# Optional BuildKit config to allow pushing to local HTTP registries
config_opt=()
[[ -n ${BUILDKITD_CONFIG:-} ]] && config_opt+=(--config "$BUILDKITD_CONFIG")

for c in docker awk timeout sort grep; do command -v "$c" &>/dev/null || { echo "✗ $c missing"; exit 1; }; done
bx_ver=$(docker buildx version | awk 'NR==1{print $2}') || {
  echo "✗ 'docker buildx' not found" >&2
  exit 1
}
if [[ $(printf '%s\n%s' "$bx_ver" 0.11 | sort -V | head -n1) != 0.11 ]]; then
  echo "✗ buildx ≥0.11 required (found $bx_ver)" >&2
  exit 1
fi

if ! docker buildx inspect "$BUILDER" &>/dev/null; then
  echo "▶ create builder '$BUILDER'"
  _run docker buildx create --name "$BUILDER" --driver docker-container --use --bootstrap \
       --driver-opt env.HOME="$HOME" --driver-opt network=host "${config_opt[@]}" \
       --buildkitd-flags '--allow-insecure-entitlement=network.host'
else
  echo "▶ reuse builder '$BUILDER'"
  if ! docker buildx inspect "$BUILDER" | grep -Eq 'worker\.network:[[:space:]]*host'; then
    echo "⚠️  builder lacks host network – recreating"
    _run docker buildx rm "$BUILDER"
    _run docker buildx create --name "$BUILDER" --driver docker-container --use --bootstrap \
         --driver-opt env.HOME="$HOME" --driver-opt network=host "${config_opt[@]}" \
         --buildkitd-flags '--allow-insecure-entitlement=network.host'
  else
    _run docker buildx use "$BUILDER"
    _run docker buildx inspect "$BUILDER" --bootstrap
  fi
fi

if [[ -f $NODES_FILE ]]; then
  echo "▶ probe remote nodes ($NODES_FILE)"
  mapfile -t IPS < <(awk '/ip:[[:space:]]/{print $2}' "$NODES_FILE" | sort -u)
  LOCAL_IPS="$(hostname -I 2>/dev/null || echo '')"
  for ip in "${IPS[@]}"; do
    if grep -qw "$ip" <<< "$LOCAL_IPS"; then
      echo "  ✓ $ip is local – already part of builder"
      continue
    fi
    if timeout 3 bash -c ">/dev/tcp/${ip}/2375" 2>/dev/null; then
      echo "  ✓ $ip reachable – adding"
      _run docker buildx create --append --name "$BUILDER" "tcp://${ip}:2375" \
           --driver-opt env.HOME="$HOME" --platform linux/arm64,linux/amd64 "${config_opt[@]}"
    else
      echo "  ⚠️  $ip unreachable – skip"
    fi
  done
fi

echo "⏳ bootstrapping Buildx builder (may pull buildkit image)"
_run docker buildx inspect "$BUILDER" --bootstrap
echo "✓ Buildx builder '$BUILDER' ready"
trap - ERR
return 0 2>/dev/null || exit 0
