#!/usr/bin/env bash
# Fail when coverage.xml is missing or outdated compared to recent test results.
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$script_dir/../lib/common.sh"

cd "$(flux_repo_root)"

COV_FILE=${1:-coverage.xml}

if [[ ! -f "$COV_FILE" ]]; then
  flux_die "$COV_FILE not found. Run 'go test' with coverage first."
fi

candidates=()
[[ -f logs/go-test.log ]] && candidates+=(logs/go-test.log)
[[ -f coverage.out ]] && candidates+=(coverage.out)
[[ -f coverage.txt ]] && candidates+=(coverage.txt)

if [[ ${#candidates[@]} -eq 0 ]]; then
  latest_src=$(find . -name '*_test.go' -type f -print0 2>/dev/null \
    | xargs -0 stat -c '%Y %n' 2>/dev/null \
    | sort -n | tail -1 | cut -d' ' -f2- || true)
  if [[ -n "$latest_src" && "$COV_FILE" -ot "$latest_src" ]]; then
    flux_die "$COV_FILE older than test file $latest_src"
  fi
else
  latest_output=$(printf '%s\n' "${candidates[@]}" \
    | xargs stat -c '%Y %n' \
    | sort -n | tail -1 | cut -d' ' -f2-)
  if [[ "$COV_FILE" -ot "$latest_output" ]]; then
    flux_die "$COV_FILE older than $latest_output"
  fi
fi

flux_log_success "$COV_FILE is up to date"
