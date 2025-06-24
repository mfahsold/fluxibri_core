#!/usr/bin/env bash
#
# scripts/rotate_logs.sh - Rotate Fluxibri logs via logrotate or a simple fallback.
# ------------------------------------------------------------------------------
set -euo pipefail

cd "$(dirname "$0")/.."

# Directory containing log files
LOG_DIR="${LOG_DIR:-logs}"
# Path to the main log file
LOG_FILE="${LOG_FILE:-$LOG_DIR/fluxi.log}"
# Retention for old logs when using the fallback logic
DAYS="${DAYS:-7}"
# compress or delete old logs when logrotate is unavailable
MODE="${MODE:-compress}"

if [[ -f "$LOG_FILE" ]] && command -v logrotate >/dev/null; then
  STATE="${LOGROTATE_STATE:-$LOG_DIR/logrotate.state}"
  CONF="${LOGROTATE_CONF:-infra/logrotate.conf}"
  logrotate -s "$STATE" "$CONF"
fi

if [[ ! -d "$LOG_DIR" ]]; then
  echo "\"$LOG_DIR\" does not exist" >&2
  exit 0
fi

if [[ "$MODE" == "compress" ]]; then
  find "$LOG_DIR" -type f -name '*.log' -mtime +"$DAYS" -exec gzip -9 {} \;
else
  find "$LOG_DIR" -type f \( -name '*.log' -o -name '*.log.gz' \) -mtime +"$DAYS" -delete
fi
