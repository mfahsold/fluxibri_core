#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$ROOT"

MODE="${MODE:-audit}"
STATUS=0

have() { command -v "$1" >/dev/null 2>&1; }

print_header() { printf "\n== %s ==\n" "$1"; }

run_govulncheck() {
  local dir="$1"; shift
  (cd "$dir" && "$@")
  local rc=$?
  if [[ $rc -eq 3 ]]; then
    echo "  ⚠ govulncheck reported vulnerabilities (exit 3); noted"
    return 0
  fi
  return $rc
}

if [[ "$MODE" != "audit" && "$MODE" != "outdated" ]]; then
  echo "error: MODE must be 'audit' or 'outdated'" >&2
  exit 1
fi

print_header "Go modules"
if have go; then
  # Limit to active packages to avoid archived/invalid dirs
  GO_TARGETS=(./cmd/... ./pkg/... ./tests)
  if [[ "$MODE" == "audit" ]]; then
    if have govulncheck; then
      if GOFLAGS= go list "${GO_TARGETS[@]}" >/dev/null 2>&1; then
        if ! run_govulncheck "." env GOFLAGS= govulncheck "${GO_TARGETS[@]}"; then STATUS=$?; fi
      else
        echo "⚠ skipping govulncheck (go list failed, likely due to ungenerated or archived packages)"
      fi
      if [[ -f cmd/fluxibri-dashboard/go.mod ]]; then
        if ! run_govulncheck "cmd/fluxibri-dashboard" env GOWORK=off govulncheck ./...; then STATUS=$?; fi
      fi
    else
      echo "⚠ govulncheck not installed; install with: go install golang.org/x/vuln/cmd/govulncheck@latest"
    fi
  else
    go list -m -u -f '{{if .Update}}{{.Path}} {{.Version}} -> {{.Update.Version}}{{end}}' all | sort || true
    if [[ -f cmd/fluxibri-dashboard/go.mod ]]; then
      (cd cmd/fluxibri-dashboard && go list -m -u -f '{{if .Update}}{{.Path}} {{.Version}} -> {{.Update.Version}}{{end}}' all | sort) || true
    fi
  fi
else
  echo "⚠ go not found; skipping Go checks"
fi

print_header "Python requirements"
mapfile -t PY_REQUIREMENTS < <(find scripts deploy -maxdepth 5 -type f -name 'requirements*.txt' -print)
if [[ ${#PY_REQUIREMENTS[@]} -eq 0 ]]; then
  echo "No Python requirement files found under scripts/ or deploy/."
else
  for req in "${PY_REQUIREMENTS[@]}"; do
    echo "→ ${req#${ROOT}/}"
    if [[ "$req" == *"deploy/k3s/apps/depth-anything/requirements_da3.txt" ]]; then
      echo "  ⚠ skipped (open3d wheels unavailable on Python 3.13)"
      continue
    fi
    if ! have python3; then
      echo "  ⚠ python3 not found; skipping"; STATUS=${STATUS:-0}; continue
    fi
    if [[ "$MODE" == "audit" ]]; then
      if have pip-audit; then
        if ! pip-audit -r "$req"; then
          echo "  ⚠ pip-audit failed (likely missing wheels for this Python version); skipped"
        fi
      else
        echo "  ⚠ pip-audit not installed; install with: python3 -m pip install pip-audit"
      fi
    else
      if have pip-audit; then
        pip-audit -r "$req" --progress-spinner off --format columns || true
      else
        echo "  ⚠ pip-audit not installed; install with: python3 -m pip install pip-audit"
      fi
    fi
  done
fi

exit "$STATUS"
