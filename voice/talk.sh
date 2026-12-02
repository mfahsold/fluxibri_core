#!/bin/bash
# One conversation with the house: voice server, client, clean shutdown.
# The server is the split chain: local Parakeet (Pi Vosk fallback) for the
# ear, the power-gated household brain, and the Pi's TTS for the mouth.
# Haru is an archived research model and is never started here.
# Usage: ./talk.sh [client options, e.g. --half-duplex]
set -euo pipefail

# This file's directory is the whole voice project: runtime, tests and the
# native client. The Python environment belongs to this checkout as well.
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
CORE="$(cd "$ROOT/.." && pwd)"
LOG="$ROOT/voice-server.log"
CLIENT="$ROOT/client/.build/fluxibri-voice-client"
PY="$ROOT/.venv/bin/python"
export PYTHONPATH="$CORE${PYTHONPATH:+:$PYTHONPATH}"

if [[ ! -x "$CLIENT" ]]; then
  echo "Der Sprachclient fehlt: $CLIENT" >&2
  echo "Baue ihn mit: make -C voice client-build" >&2
  exit 1
fi

pkill -f "voice.fluxibri_voice|voice.asr_worker_process" 2>/dev/null || true
sleep 0.5
# One previous session stays as voice-server.log.1 for debugging; older
# ones are gone. A log that survives nothing is a log that teaches nothing.
[[ -s "$LOG" ]] && mv "$LOG" "$LOG.1"
: > "$LOG"

TMP="${TMPDIR:-/tmp}"
SOCK="${CHAIN_SOCKET:-$TMP/voice.sock}"
CHAIN_SOCKET="$SOCK" "$PY" -u -m voice.fluxibri_voice >>"$LOG" 2>&1 &

# Readiness = a CONNECTABLE socket, not an existing file: a killed server
# leaves its corpse in $TMPDIR, and -S alone let the client dial the dead
# file while the fresh server was still binding (2026-12-02, the readiness
# race that fed our own cleanup pkill a healthy child).
READY=""
for _ in $(seq 1 15); do
  if "$PY" - "$SOCK" <<'PYX' >/dev/null 2>&1
import socket, sys
s = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
s.settimeout(1)
s.connect(sys.argv[1])
PYX
  then READY=1; break; fi
  sleep 1
done
[[ -n "$READY" ]] || { echo "server antwortet nicht auf $SOCK (siehe $LOG)"; exit 1; }

"$CLIENT" --socket "$SOCK" "$@" || true
pkill -f "voice.fluxibri_voice|voice.asr_worker_process" 2>/dev/null || true
echo "Protokoll: $LOG"
