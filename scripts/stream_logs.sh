#!/usr/bin/env bash
# stream_logs.sh – colourised tail-f für alle *.log-Dateien ©2025
set -euo pipefail
shopt -s nullglob          # pattern ohne Treffer ⇒ leer

LOG_DIR="logs"; INTERVAL=2; NO_COLOR=0
while [[ $# -gt 0 ]]; do
  case $1 in
    -d|--dir)     LOG_DIR=$2;  shift ;;
    -r|--refresh) INTERVAL=$2; shift ;;
    --no-color)   NO_COLOR=1 ;;
  esac; shift
done
[[ -d $LOG_DIR ]] || { echo "No log dir '$LOG_DIR'" >&2; exit 1; }

declare -A COL MAP                 # COL[filename]=ansi-color ; MAP[path]=1
palette=(31 32 33 34 35 36 91 92 93 94 95 96)

_pick_color() {
  [[ $NO_COLOR == 1 ]] && { echo ""; return; }
  local fname=$1
  [[ -z ${COL[$fname]+x} ]] && COL[$fname]=${palette[$(( ${#COL[@]} % ${#palette[@]} ))]}
  echo "${COL[$fname]}"
}

_tail_file() {                     # $1 = full path
  local fpath=$1 fname=${fpath##*/}; [[ $fname == "stream.log" ]] && return
  [[ -n ${MAP[$fpath]+x} ]] && return               # bereits getailt
  MAP[$fpath]=1

  local col=$(_pick_color "$fname"); local pre="" post=""
  [[ -n $col ]] && { pre="\e[${col}m"; post="\e[0m"; }

  tail -n20 -F "$fpath" 2>/dev/null | \
  while IFS= read -r line; do
    [[ -z $line ]] && continue
    printf '%s[%s] %s%s\n' "$pre" "$fname" "$line" "$post"
  done &
}

# existierende Logs anhängen
for f in "$LOG_DIR"/*.log; do _tail_file "$f"; done

# neue Dateien mit inotify oder Polling
if command -v inotifywait &>/dev/null; then
  inotifywait -mq -e create --format '%w%f' "$LOG_DIR" | \
    while read -r nf; do [[ $nf == *.log ]] && _tail_file "$nf"; done &
else
  echo "[stream_logs] no inotifywait – polling ${INTERVAL}s" >&2
  while sleep "$INTERVAL"; do for f in "$LOG_DIR"/*.log; do _tail_file "$f"; done; done &
fi
wait
