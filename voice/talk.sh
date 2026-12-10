#!/bin/bash
# One conversation with the house: voice server, client, clean shutdown.
# The server is the split chain: local Parakeet (Pi Vosk fallback) for the
# ear, the power-gated household brain, and the Pi's TTS for the mouth.
# Haru is an archived research model and is never started here.
# Usage: ./talk.sh [client options, e.g. --half-duplex] [--debug]
set -uo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
CORE="$(cd "$ROOT/.." && pwd)"
LOG="$ROOT/voice-server.log"
CLIENT_LOG="${FLUXIBRI_CLIENT_LOG:-$ROOT/voice-client.jsonl}"
CLIENT="$ROOT/client/.build/fluxibri-voice-client"
PY="$ROOT/.venv/bin/python"
export PYTHONPATH="$CORE${PYTHONPATH:+:$PYTHONPATH}"
export FLUXIBRI_CLIENT_LOG="$CLIENT_LOG"
export FLUXIBRI_LOG_JSON="${FLUXIBRI_LOG_JSON:-$ROOT/voice-server.jsonl}"
for _arg in "$@"; do
  if [[ "$_arg" == "--debug" ]]; then
    export FLUXIBRI_LOG_LEVEL=DEBUG
    export FLUXIBRI_DEBUG=1
  fi
done

say_error() { printf '⚠ fluxibri: %s\n' "$*" >&2; }

if [[ ! -x "$CLIENT" ]]; then
  say_error "Der Sprachclient fehlt: $CLIENT"
  echo "  Baue ihn mit: make -C voice client-build" >&2
  exit 1
fi
if [[ ! -x "$PY" ]]; then
  say_error "Die Python-Umgebung fehlt: $PY"
  echo "  Richte sie mit: make -C voice setup-voice"
  exit 1
fi

pkill -f "voice.fluxibri_voice|voice.asr_worker_process" 2>/dev/null || true
sleep 0.5
# One previous session stays as .1 for debugging; older ones are gone.
[[ -s "$LOG" ]] && mv "$LOG" "$LOG.1"
: > "$LOG"
[[ -s "$CLIENT_LOG" ]] && mv "$CLIENT_LOG" "$CLIENT_LOG.1"
: > "$CLIENT_LOG"
[[ -s "$FLUXIBRI_LOG_JSON" ]] && mv "$FLUXIBRI_LOG_JSON" "$FLUXIBRI_LOG_JSON.1"
: > "$FLUXIBRI_LOG_JSON"

TMP="${TMPDIR:-/tmp}"
SOCK="${CHAIN_SOCKET:-$TMP/voice.sock}"
CHAIN_SOCKET="$SOCK" "$PY" -u -m voice.fluxibri_voice >>"$LOG" 2>&1 &
SERVER_PID=$!
cleanup() {
  trap - EXIT
  kill "$SERVER_PID" 2>/dev/null || true
  pkill -f "voice.fluxibri_voice|voice.asr_worker_process" 2>/dev/null || true
  wait "$SERVER_PID" 2>/dev/null || true
}
trap cleanup EXIT
# Do not let bash turn Ctrl+C into a successful end of a conversation.
# The client catches SIGINT for its own audio cleanup; this status belongs to
# the front door and matches the Python launcher's KeyboardInterrupt path.
trap 'exit 130' INT
trap 'exit 143' TERM

# Readiness = a CONNECTABLE socket, not an existing file: a killed server
# leaves its corpse in $TMPDIR, and -S alone let the client dial the dead
# file while the fresh server was still binding.
READY=""
for _ in $(seq 1 15); do
  if ! kill -0 "$SERVER_PID" 2>/dev/null; then
    say_error "Der Sprachserver ist beim Start abgestürzt."
    echo "  Die letzten Meldungen aus $LOG:" >&2
    tail -n 8 "$LOG" >&2 || true
    exit 1
  fi
  if "$PY" - "$SOCK" <<'PYX' >/dev/null 2>&1
import socket, sys
s = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
s.settimeout(1)
s.connect(sys.argv[1])
PYX
  then READY=1; break; fi
  sleep 1
done
if [[ -z "$READY" ]]; then
  say_error "Der Sprachserver antwortet nicht auf $SOCK."
  echo "  Die letzten Meldungen aus $LOG:" >&2
  tail -n 8 "$LOG" >&2 || true
  exit 1
fi

"$CLIENT" --socket "$SOCK" "$@"
CLIENT_STATUS=$?
# Ctrl+C is the normal end of a voice session, not a client failure.
if [[ $CLIENT_STATUS -ne 0 && $CLIENT_STATUS -ne 130 ]]; then
  say_error "Der Sprachclient wurde mit Status $CLIENT_STATUS beendet."
  echo "  Server:  $LOG / $FLUXIBRI_LOG_JSON" >&2
  echo "  Client:  $CLIENT_LOG" >&2
  echo "  Debug:   fluxibri voice --debug" >&2
  exit "$CLIENT_STATUS"
fi
echo "Protokoll: $LOG"
echo "Details:   $FLUXIBRI_LOG_JSON"
echo "Client:    $CLIENT_LOG"
