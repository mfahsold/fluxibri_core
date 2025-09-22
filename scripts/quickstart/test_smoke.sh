#!/usr/bin/env bash
# Quickstart smoke-tests phase: run extended integration checks on demand.
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$script_dir/common.sh"

force=0
timeout_seconds=${QUICKSTART_SMOKE_TIMEOUT:-1800}
run_attach=1

usage() {
  cat <<'EOF'
Usage: test_smoke.sh [--force] [--timeout <seconds>] [--skip-attach]

Runs 'make test-smoke' and optional smoke harness under a timeout guard.
EOF
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --force)
      force=1
      ;;
    --timeout)
      timeout_seconds="$2"
      shift
      ;;
    --skip-attach)
      run_attach=0
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    *)
      flux_die "Unknown smoke option: $1"
      ;;
  esac
  shift
done

phase_id="smoketests"
phase_label="Smoke tests"
qs_phase_start "$phase_id" "$phase_label"

repo_root="$(qs_repo_root)"
cd "$repo_root"

if [[ -f local_env/llama_env.sh ]]; then
  # shellcheck disable=SC1091
  source local_env/llama_env.sh
fi

stamp="$(qs_stamp_path "$phase_id")"
if (( force == 0 )) && ! qs_sources_changed_since_stamp "$stamp" cmd pkg tests go.mod go.sum; then
  qs_phase_skip "$phase_id" "sources unchanged" "$phase_label"
  exit 0
fi

if ! qs_timeout_cmd "$timeout_seconds" env NO_DOTENV=1 CGO_ENABLED=1 make test-smoke; then
  flux_die "Smoke go tests failed"
fi

if (( run_attach )); then
  flux_run_step "Running smoke harness" scripts/run_smoke_tests.sh --attach
fi

qs_phase_complete "$phase_id" "$phase_label"
