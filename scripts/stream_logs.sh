#!/usr/bin/env bash
# stream_logs.sh – live-tail colourised log output  ©2025

set -euo pipefail
shopt -s nullglob       # globs expand to nothing instead of literal

# ───────────── CLI args ─────────────
LOG_DIR="logs"
INTERVAL=2
while [[ $# -gt 0 ]]; do
  case $1 in
    -d|--dir)   LOG_DIR=$2; shift ;;
    -r|--refresh) INTERVAL=$2; shift ;;
    --no-color) NO_COLOR=1 ;;
  esac; shift
done
[[ -d $LOG_DIR ]] || { echo "No log dir '$LOG_DIR'." >&2; exit 1; }

# ───────────── internal state ─────────────
declare -A FILE_COLOR=()
declare -A TAILED=()
IGNORE_LIST=(stream.log)

palette=(31 32 33 34 35 36 91 92 93 94 95 96)

_color() {
  local key=$1
  [[ -n ${NO_COLOR:-} ]] && { echo ""; return; }
  [[ -z ${FILE_COLOR[$key]+x} ]] &&
      FILE_COLOR[$key]=${palette[$(( ${#FILE_COLOR[@]} % ${#palette[@]} ))]}
  echo "${FILE_COLOR[$key]}"
}

_is_ignored() {                      # $1=filePath
  local base=${1##*/}
  for ig in "${IGNORE_LIST[@]}"; do [[ $base == "$ig" ]] && return 0; done
  return 1
}

_tail() {                            # $1=filePath
  _is_ignored "$1" && return
  [[ -n ${TAILED[$1]+x} ]] && return
  TAILED[$1]=1

  local base=${1##*/} col=$(_color "$base")
  local pre="" post=""
  [[ -n $col ]] && { pre="\e[${col}m"; post="\e[0m"; }

  tail -n20 -F "$1" 2>/dev/null | while IFS= read -r line; do
    [[ -z $line ]] && continue
    printf '%s[%s] %s%s\n' "$pre" "$base" "$line" "$post"
  done &
}

# initial scan
for f in "$LOG_DIR"/*.log; do _tail "$f"; done

# watch for new files (prefer inotify)
if command -v inotifywait &>/dev/null; then
  inotifywait -mq -e create --format '%w%f' "$LOG_DIR" |
    while read -r nf; do [[ $nf == *.log ]] && _tail "$nf"; done &
else
  echo "[stream_logs] no inotifywait – polling $INTERVAL s" >&2
  while sleep "$INTERVAL"; do for f in "$LOG_DIR"/*.log; do _tail "$f"; done; done &
fi

wait
