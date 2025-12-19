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

# Load .env file to check FLUXIBRI_BACKEND
if [[ -f .env ]]; then
  # shellcheck disable=SC1091
  source .env
fi

if [[ -f config/env/llama_env.sh ]]; then
  # shellcheck disable=SC1091
  source config/env/llama_env.sh
fi

stamp="$(qs_stamp_path "$phase_id")"
if (( force == 0 )) && ! qs_sources_changed_since_stamp "$stamp" cmd pkg tests go.mod go.sum; then
  qs_phase_skip "$phase_id" "sources unchanged" "$phase_label"
  exit 0
fi

# Decide which test suite to run based on the backend
if [[ "${FLUXIBRI_BACKEND:-}" == "ollama" ]] || [[ "${FLUXIBRI_BACKEND:-}" == "localai" ]]; then
  flux_log_info "HTTP backend detected. Running quick, non-CGO tests."
  if ! qs_timeout_cmd "$timeout_seconds" env NO_DOTENV=1 make test-quick; then
    flux_die "Quick go tests failed"
  fi
else
  flux_log_info "Default/CGO backend detected. Running full smoke tests."
  if ! qs_timeout_cmd "$timeout_seconds" env NO_DOTENV=1 CGO_ENABLED=1 make test-smoke; then
    flux_die "Smoke go tests failed"
  fi
fi

if (( run_attach )); then
  flux_log_info "Starting devstack for smoke harness"
  mkdir -p logs
  ts=$(date '+%Y%m%d-%H%M%S')
  log_file="logs/devstack_smoke_${ts}.log"
  qs_prepare_go_run_flux_cmd
  flux_cmd=("./fluxibri" devstack)
  if [[ ! -x ./fluxibri ]]; then
    flux_cmd=("${QS_GO_RUN_FLUX_CMD[@]}" devstack)
  fi
  # Only build container images when explicitly requested
  if [[ "${QUICKSTART_SMOKE_BUILD_IMAGES:-}" == "1" ]]; then
    flux_cmd+=(--build-images)
  fi
  (
    # Disable HF model auto-sync during smoke harness to avoid 401 noise and
    # network stalls in CI or offline environments. Also run worker in insecure
    # mode to skip TLS for local testing.
    RUN_SMOKE_TESTS=0 HF_TOKEN= WORKER_INSECURE=1 "${flux_cmd[@]}" 2>&1 | tee "$log_file"
  ) &
  devstack_pid=$!
  trap 'kill "$devstack_pid" 2>/dev/null || true' EXIT
  SMOKE_SKIP_EMB_SEED=1 flux_run_step "Running smoke harness" scripts/run_smoke_tests.sh --attach
  kill "$devstack_pid" 2>/dev/null || true
  wait "$devstack_pid" 2>/dev/null || true
  trap - EXIT
else
  SMOKE_SKIP_EMB_SEED=1 flux_run_step "Running smoke harness" scripts/run_smoke_tests.sh
fi

qs_phase_complete "$phase_id" "$phase_label"
