#!/usr/bin/env bash
# fluxi.sh — Build/Start/Stop-Wrapper für Fluxibri
set -euo pipefail

# Wechsel ins Repo-Root
cd "$(dirname "$0")/.."

# Logging
LOG_FILE=${LOG_FILE:-logs/fluxi.log}
mkdir -p "$(dirname "$LOG_FILE")"
exec > >(tee -a "$LOG_FILE") 2>&1

usage() {
  cat <<EOF
Usage: $(basename "$0") up|build|down|deinstall|env-info [options]

Commands:
  up           Startet die Komponenten (ohne Neu-Build)
  build        Baut alle Images und startet dann 'up'
  down         Stoppt alle Services und räumt auf
  deinstall    Entfernt zusätzlich Volumes, Registry, Cache
  env-info     Gibt System- und Umgebungsinfos aus

Optionen:
  -v, --verbose   Behalte ausführliche Ausgabe auch bei 'down'
  --reset-repo    Beim 'down' das Repo auf tracked State zurücksetzen
  (weitere Flags werden für die Unter-Skripte durchgereicht)
EOF
}

# Argumente parsen
if [[ $# -lt 1 ]]; then usage; exit 1; fi
cmd=$1; shift

# Standard: verbose
VERBOSE=1
# Für 'down' und 'deinstall' sammeln wir Reset-Flag
RESET_REPO=0
ARGS=()

while (( $# )); do
  case $1 in
    -v|--verbose)      VERBOSE=1 ;;
    --reset-repo)      RESET_REPO=1 ;;
    --prune-builder|--prune-volumes|--force)
                       ARGS+=("$1") ;;
    *)                 ARGS+=("$1") ;;
  esac
  shift
done

# Hilfsfunktion: Run mit optional -v
run() {
  if (( VERBOSE )); then
    "$@" 
  else
    "$@" &>/dev/null
  fi
}

case $cmd in
  env-info)
    scripts/collect_env_info.sh
    ;;

  up)
    trap 'scripts/fluxi.sh down -v' ERR INT
    run scripts/run_everything.sh "${ARGS[@]}"
    ;;

  build)
    run scripts/build_everything.sh "${ARGS[@]}"
    exec scripts/fluxi.sh up -v "${ARGS[@]}"
    ;;

  down|deinstall)
    # Cleanup mit Go-Tool
    run go run ./cmd/cleanup_env --force --skip-prune "${ARGS[@]}"
    if (( RESET_REPO )); then
      run bash scripts/reset_repo_keep_models.sh --force
    fi
    rm -rf registry-data redis_data
    if [[ $cmd == deinstall ]]; then
      rm -rf logs .buildx-cache
    fi
    ;;

  *)
    usage
    exit 1
    ;;
esac
