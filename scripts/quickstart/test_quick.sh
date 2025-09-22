#!/usr/bin/env bash
# Quickstart quick-tests phase: run the fast Go test suite.
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$script_dir/common.sh"

force=0
timeout_seconds=${QUICKSTART_TEST_TIMEOUT:-900}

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

phase_id="quicktests"
phase_label="Quick tests"
qs_phase_start "$phase_id" "$phase_label"

repo_root="$(qs_repo_root)"
cd "$repo_root"

stamp="$(qs_stamp_path "$phase_id")"
if (( force == 0 )) && ! qs_sources_changed_since_stamp "$stamp" cmd pkg tests go.mod go.sum; then
  qs_phase_skip "$phase_id" "sources unchanged" "$phase_label"
  exit 0
fi

if ! qs_timeout_cmd "$timeout_seconds" make test-quick; then
  flux_die "Quick tests failed"
fi

qs_phase_complete "$phase_id" "$phase_label"
