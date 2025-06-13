#!/usr/bin/env bash
# -----------------------------------------------------------------------------
#  setup_buildx_builder.sh
#
#  Initialisiert (oder erweitert) einen Docker-Buildx-Builder, optional mit
#  Remote-Nodes (TCP :2375).  Kann normal *oder* via `source` verwendet werden.
#
#  Flags:
#    --builder <name>   Name des Builders      (default: llmbuilder)
#    --nodes   <file>   YAML mit Node-IPs      (default: infra/nodes.yaml)
#    --dry-run         Nur Kommandos anzeigen
#    --verbose         set -x
# -----------------------------------------------------------------------------
set -uo pipefail
shopt -s inherit_errexit 2>/dev/null || true

SELF="${BASH_SOURCE[0]}"
IS_SOURCED=0; [[ "${SELF}" != "$0" ]] && IS_SOURCED=1

trap 'rc=$?;
      echo "🚨 buildx-setup failed (rc=$rc) @ ${SELF}:${LINENO}" >&2;
      [[ $IS_SOURCED -eq 1 ]] && return $rc || exit $rc' ERR

# --------------------------- Optionen ---------------------------------------
BUILDER="llmbuilder"
NODES_FILE="infra/nodes.yaml"
DRY_RUN=0
VERBOSE=0

while [[ $# -gt 0 ]]; do
  case "$1" in
    --builder) BUILDER="$2"; shift ;;
    --nodes)   NODES_FILE="$2"; shift ;;
    --dry-run) DRY_RUN=1 ;;
    --verbose) VERBOSE=1 ;;
    -h|--help)
      sed -n '1,/^# ----------------------------------------------------------------------------/p' "$SELF"; exit 0 ;;
    *) echo "❓ Unbekannte Option $1"; exit 1 ;;
  esac; shift
done

[[ $VERBOSE -eq 1 ]] && set -x
run() { [[ $DRY_RUN -eq 1 ]] && echo "+ $*" || eval "$*"; }

# ------------------------ Werkzeug-Checks -----------------------------------
REQUIRED_CMDS=(docker awk timeout sort grep)
if [[ $DRY_RUN -eq 0 ]]; then
  for c in "${REQUIRED_CMDS[@]}"; do
    command -v "$c" &>/dev/null || { echo "❌ $c fehlt – installieren & erneut versuchen."; exit 1; }
  done
fi
docker buildx version >/dev/null || {
  echo "❌ Docker-Buildx Plugin fehlt – s. offizielle Docs" >&2;  # docs.docker.com :contentReference[oaicite:0]{index=0}
  exit 1;
}

# -------------------------- Lokaler Builder ---------------------------------
if ! docker buildx inspect "$BUILDER" &>/dev/null; then
  echo "▶ Erstelle neuen Builder '$BUILDER' (docker-container-Driver)"    # docs.docker.com :contentReference[oaicite:1]{index=1}
  run docker buildx create --name "$BUILDER" --driver docker-container --use --bootstrap \
        --buildkitd-flags '--allow-insecure-entitlement=network.host'
else
  echo "▶ Verwende bestehenden Builder '$BUILDER'"
  run docker buildx use "$BUILDER"                                   # docs.docker.com :contentReference[oaicite:2]{index=2}
  run docker buildx inspect "$BUILDER" --bootstrap
fi

# -------------------------- Remote Nodes ------------------------------------
if [[ -f "$NODES_FILE" ]]; then
  echo "▶ Prüfe Remote-Worker in $NODES_FILE"
  # IP-Adressen aus YAML holen (z.B.  ip: 192.168.1.42)
  mapfile -t NODE_IPS < <(awk '/ip:[[:space:]]/{print $2}' "$NODES_FILE" | sort -u)   # awk usage :contentReference[oaicite:3]{index=3}
  for ip in "${NODE_IPS[@]}"; do
    if timeout 3 bash -c ">/dev/tcp/${ip}/2375" 2>/dev/null; then      # timeout-Trick :contentReference[oaicite:4]{index=4}
      echo "  ✅ $ip erreichbar – wird als Buildx-Node hinzugefügt"
      run docker buildx create --append --name "$BUILDER" "tcp://${ip}:2375" \
            --platform linux/arm64,linux/amd64                       # remote driver :contentReference[oaicite:5]{index=5}
    else
      echo "  ⚠️  $ip nicht erreichbar (Port 2375) – übersprungen"
    fi
  done
else
  echo "🔸 $NODES_FILE nicht gefunden – überspringe Remote-Worker"
fi

# -------------------------- Abschluss-Info ----------------------------------
run docker buildx inspect "$BUILDER" --bootstrap                      # inspect usage :contentReference[oaicite:6]{index=6}
echo "🏁 Buildx-Builder '$BUILDER' ist einsatzbereit"

# Beim Sourcen nicht das übergeordnete Skript abbrechen
return 0 2>/dev/null || true
