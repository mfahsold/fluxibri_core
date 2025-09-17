#!/usr/bin/env bash
# Rotate Fluxibri logs via logrotate or a simple fallback.
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$script_dir/../lib/common.sh"

cd "$(flux_repo_root)"

LOG_DIR="${LOG_DIR:-logs}"
LOG_FILE="${LOG_FILE:-$LOG_DIR/fluxi.log}"
DAYS="${DAYS:-7}"
MODE="${MODE:-compress}"

if [[ -f "$LOG_FILE" ]] && command -v logrotate >/dev/null; then
  STATE="${LOGROTATE_STATE:-$LOG_DIR/logrotate.state}"
  CONF="${LOGROTATE_CONF:-infra/logrotate.conf}"
  logrotate -s "$STATE" "$CONF"
fi

if [[ ! -d "$LOG_DIR" ]]; then
  flux_log_warn "$LOG_DIR does not exist"
  exit 0
fi

if [[ "$MODE" == "compress" ]]; then
  find "$LOG_DIR" -type f -name '*.log' -mtime +"$DAYS" -exec gzip -9 {} \;
else
  find "$LOG_DIR" -type f \( -name '*.log' -o -name '*.log.gz' \) -mtime +"$DAYS" -delete
fi

flux_log_success "Log rotation complete"
