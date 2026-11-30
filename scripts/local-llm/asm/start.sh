#!/usr/bin/env bash
# start.sh — boot the Lima VM and the asm micro-tier relay on 127.0.0.1:8099.
#
# The relay wraps `asm-llm --chat` (Qwen3-0.6B, pure x86-64 assembly) which
# runs inside the `fluxibri-llm` Lima VM under macOS Intel-binary translation.
# The binary and the .asmbin weights live in the guest at ~/llm — see
# docs/models.md ("Micro tier") for the one-time setup.
#
# Usage: scripts/local-llm/asm/start.sh        # start (idempotent)
#        scripts/local-llm/asm/start.sh stop   # stop relay + VM
set -euo pipefail

VM=fluxibri-llm
PORT=8099
RELAY_SRC="$(cd "$(dirname "$0")" && pwd)/relay.py"

start() {
  if ! limactl list 2>/dev/null | grep -q "$VM"; then
    echo "Lima VM '$VM' missing. See docs/models.md (Micro tier setup)." >&2
    exit 1
  fi
  limactl start "$VM" >/dev/null 2>&1 || true
  # Stop an old relay first. Its own command line must not contain the match
  # string, so the pattern stays bracket-escaped and lives in its own call.
  limactl shell "$VM" -- bash -c 'pkill -f "[r]elay.py" 2>/dev/null || true'
  # Copy the current relay into the guest (guest $HOME is local disk; the
  # host checkout arrives over virtiofs at /Users/...). The ssh channel can
  # linger on the detached child, so cap the call — the health check below
  # is the real verification.
  timeout 20 limactl shell "$VM" -- bash -c "cp '$RELAY_SRC' ~/llm/relay.py && cd ~/llm \
    && setsid nohup python3 relay.py --bin ./bin/asm-llm \
         --model qwen3-0.6b-q8_0.asmbin --port $PORT --threads 4 \
         --alias asm-qwen3-0.6b </dev/null > relay.log 2>&1 & sleep 4" || true
  # Lima forwards guest listening ports to the host automatically.
  if curl -sf --max-time 5 "http://127.0.0.1:$PORT/healthz" >/dev/null; then
    echo "asm relay up on 127.0.0.1:$PORT"
  else
    echo "relay did not answer on $PORT; check:" >&2
    echo "  limactl shell $VM -- tail ~/llm/relay.log" >&2
    exit 1
  fi
}

stop() {
  limactl shell "$VM" -- bash -c 'pkill -f "[r]elay.py" 2>/dev/null || true' 2>/dev/null || true
  limactl stop "$VM" >/dev/null 2>&1 || true
  echo "asm relay and VM stopped"
}

case "${1:-start}" in
  start) start ;;
  stop)  stop ;;
  *) echo "usage: $0 [start|stop]" >&2; exit 2 ;;
esac
