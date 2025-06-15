#!/usr/bin/env bash
# Compress or remove log files older than the given threshold.
set -euo pipefail

cd "$(dirname "$0")/.."

LOG_DIR="${LOG_DIR:-logs}"
DAYS="${DAYS:-7}"
MODE="${MODE:-compress}"  # compress or delete

if [[ ! -d "$LOG_DIR" ]]; then
  echo "\"$LOG_DIR\" does not exist" >&2
  exit 0
fi

if [[ "$MODE" == "compress" ]]; then
  find "$LOG_DIR" -type f -name '*.log' -mtime +"$DAYS" -exec gzip -9 {} \;
else
  find "$LOG_DIR" -type f \( -name '*.log' -o -name '*.log.gz' \) -mtime +"$DAYS" -delete
fi
