#!/usr/bin/env bash
# Preflight helper to prep Fluxibri TUI prerequisites without duplicating TUI flows
set -euo pipefail
script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$script_dir/../lib/common.sh"
cd "$(flux_repo_root)"

LOG_DIR="logs"
flux_ensure_dir "$LOG_DIR"
LOG_FILE="${LOG_DIR}/tui_preflight_$(date +%Y%m%d-%H%M%S).log"
exec > >(tee -a "$LOG_FILE") 2>&1

flux_log_info "Starting Fluxibri TUI preflight (log: $LOG_FILE)"

SKIP_BUILD=0
SKIP_CHECK=0
SKIP_STACK_BUILD=0
while (( $# > 0 )); do
  case "$1" in
    --skip-build)
      SKIP_BUILD=1
      ;;
    --skip-check)
      SKIP_CHECK=1
      ;;
    --skip-stack-build)
      SKIP_STACK_BUILD=1
      ;;
    --help|-h)
      cat <<USAGE
Usage: scripts/checks/tui_preflight.sh [--skip-build] [--skip-check] [--skip-stack-build]

Runs the minimal setup needed before launching the Fluxibri TUI.
 - Builds the local fluxibri CLI unless --skip-build is set.
 - Installs system prerequisites via 'fluxibri install --yes'.
 - Verifies the environment with 'fluxibri check --strict -v' unless --skip-check is set.
 - Builds the Docker stack images (no compose) unless --skip-stack-build is set.
Logs are stored in $LOG_FILE.
USAGE
      exit 0
      ;;
    *)
      flux_die "Unknown flag: $1"
      ;;
  esac
  shift
done

if (( SKIP_BUILD == 0 )); then
  flux_run_step "Build fluxibri CLI" go build -o ./fluxibri ./cmd/fluxibri
else
  flux_log_info "Skipping fluxibri build (--skip-build)"
fi

flux_run_step "Install system prerequisites" ./fluxibri install --yes

if (( SKIP_CHECK == 0 )); then
  flux_run_step "Verify environment" ./fluxibri check --strict -v
else
  flux_log_info "Skipping environment verification (--skip-check)"
fi

if (( SKIP_STACK_BUILD == 0 )); then
  flux_run_step "Build stack images" ./fluxibri install stack --mode docker --build --compose=false --push=false -v
else
  flux_log_info "Skipping stack image build (--skip-stack-build)"
fi

flux_log_success "Preflight complete. Launch the TUI with './fluxibri up' when ready."
