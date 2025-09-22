#!/usr/bin/env bash
# Minimal end-to-end demo: start a lightweight dev stack and ask the orchestrator.
# Uses the BitNet backend (stub) for a fast, CGO-free run.
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")"/../.. && pwd)"
cd "$repo_root"

if [[ ! -x ./fluxibri ]]; then
  echo "▶ building fluxibri CLI (bitnet stub)…" >&2
  CGO_ENABLED=${CGO_ENABLED:-0} go build -tags bitnet -o fluxibri ./cmd/fluxibri
fi

export FLUXIBRI_BACKEND=bitnet

cleanup() {
  echo "▶ stopping dev stack…" >&2
  ./fluxibri dev-down >/dev/null 2>&1 || true
}
trap cleanup EXIT

echo "▶ starting dev stack (bitnet)…" >&2
./fluxibri devstack >/dev/null 2>&1 &
stack_pid=$!

# Wait for orchestrator via self-check (up to 120s)
echo "▶ waiting for orchestrator…" >&2
deadline=$((SECONDS + 120))
until ./fluxibri self-check >/dev/null 2>&1; do
  if (( SECONDS >= deadline )); then
    echo "✖ orchestrator not reachable within 120s" >&2
    exit 1
  fi
  sleep 1
done

echo "▶ asking orchestrator…" >&2
./fluxibri ask "Hello, Fluxibri!" --timeout 30

echo "✔ done" >&2
