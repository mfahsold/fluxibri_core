#!/usr/bin/env bash
# Consolidated Fluxibri test runner wrapper.
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
repo_root="$(cd "$script_dir/../.." && pwd)"

# shellcheck disable=SC1091
if [[ -f "$repo_root/scripts/lib/common.sh" ]]; then
  # shellcheck disable=SC1091
  source "$repo_root/scripts/lib/common.sh"
else
  flux_log_info()  { printf 'ℹ️  %s\n' "$*"; }
  flux_log_warn()  { printf '⚠️  %s\n' "$*" >&2; }
  flux_log_error() { printf '❌ %s\n' "$*" >&2; }
fi

usage() {
  cat <<'EOF'
Usage: scripts/test/run_tests.sh [subcommand] [-- extra args]

Subcommands:
  unit               Run go test ./... (default)
  smoke              Run scripts/checks/run_smoke_tests.sh (passes through extra args)
  extended-smoke     Run go smoke tag suites (mirrors scripts/test_smoke.sh)
  quickstart-smoke   Run scripts/quickstart/test_smoke.sh
  all                Run unit + extended-smoke + smoke sequentially

Examples:
  scripts/test/run_tests.sh
  scripts/test/run_tests.sh smoke -- --verbose
  scripts/test/run_tests.sh all
EOF
}

run_unit_tests() {
  flux_log_info "Running unit test suite (go test ./...)"
  (cd "$repo_root" && go test ./...)
}

run_extended_smoke() {
  flux_log_info "Running extended smoke tag suites"
  (cd "$repo_root" && go test -tags smoke ./...)
  (cd "$repo_root" && go test -tags memvid_integration ./pkg/memvid)
}

run_smoke_suite() {
  flux_log_info "Running smoke harness"
  "$repo_root/scripts/checks/run_smoke_tests.sh" "$@"
}

run_quickstart_smoke() {
  flux_log_info "Running quickstart smoke harness"
  "$repo_root/scripts/quickstart/test_smoke.sh"
}

main() {
  local subcmd="${1:-unit}"
  local passthrough=()
  if [[ $# -gt 0 ]]; then
    shift
  fi

  while [[ $# -gt 0 ]]; do
    case "$1" in
      --)
        shift
        passthrough+=("$@")
        break
        ;;
      -h|--help)
        usage
        return 0
        ;;
      *)
        passthrough+=("$1")
        shift
        ;;
    esac
  done

  case "$subcmd" in
    unit)
      run_unit_tests
      ;;
    extended-smoke)
      run_extended_smoke
      ;;
    smoke)
      run_smoke_suite "${passthrough[@]}"
      ;;
    quickstart-smoke)
      run_quickstart_smoke
      ;;
    all)
      local rc=0
      run_unit_tests || rc=$?
      run_extended_smoke || rc=$?
      run_smoke_suite "${passthrough[@]}" || rc=$?
      return "$rc"
      ;;
    -h|--help)
      usage
      return 0
      ;;
    *)
      flux_log_error "Unknown subcommand: $subcmd"
      usage
      return 1
      ;;
  esac
}

main "$@"
