#!/usr/bin/env bash
# Quickstart quick-tests phase: run the fast Go test suite.
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$script_dir/common.sh"

force=0
timeout_seconds=${QUICKSTART_TEST_TIMEOUT:-600}
failfast_default=${QUICKSTART_FAILFAST:-1}
pkg_filter=${QUICK_TEST_PKGS:-}

usage() {
  cat <<'EOF'
Usage: test_quick.sh [--force] [--timeout <seconds>]

Runs 'make test-quick' (CGO disabled by default) under a timeout guard.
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
    --no-failfast)
      failfast_default=0
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    *)
      flux_die "Unknown test option: $1"
      ;;
  esac
  shift
done

run_mode=${QUICKSTART_TEST_MODE:-changed}
if [[ "$run_mode" == "core" ]]; then
  phase_id="quicktests-core"
  phase_label="Quick core tests"
else
  phase_id="quicktests"
  phase_label="Quick tests"
fi
qs_phase_start "$phase_id" "$phase_label"

repo_root="$(qs_repo_root)"
cd "$repo_root"

stamp="$(qs_stamp_path "$phase_id")"

# Default to changed-only mode, but allow full run
if [[ "$run_mode" == "full" ]]; then
  flux_log_info "Running full quick test suite"
  pkg_filter="" # No filter, use Makefile default
elif [[ "$run_mode" == "core" ]]; then
  flux_log_info "Running core tests only"
  if ! qs_timeout_cmd "$timeout_seconds" make test-quick-core; then
    flux_die "Core tests failed"
  fi
  qs_phase_complete "$phase_id" "$phase_label"
  exit 0
else # 'changed' is the default
  if (( force == 0 )) && [[ -f "$stamp" ]]; then
    pkg_filter=$(scripts/checks/go_pkgs_from_stamp.sh "$stamp" ./cmd ./pkg ./tests)
    if [[ -z "$pkg_filter" ]]; then
      qs_phase_skip "$phase_id" "sources unchanged" "$phase_label"
      exit 0
    fi
    flux_log_info "Testing changed packages"
  else
    flux_log_info "No stamp file or --force used, running full quick suite"
    pkg_filter="" # No filter
  fi
fi

if [[ -n "$pkg_filter" ]]; then
  export QUICK_TEST_PACKAGES="$pkg_filter"
fi

extra_flags=()
if (( failfast_default == 1 )); then
  extra_flags+=('-failfast')
fi
export QUICK_TEST_FLAGS="${QUICK_TEST_FLAGS:-} ${extra_flags[*]}"

if ! qs_timeout_cmd "$timeout_seconds" make test-quick; then
  flux_die "Quick tests failed"
fi

qs_phase_complete "$phase_id" "$phase_label"
