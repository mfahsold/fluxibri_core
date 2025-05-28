#!/usr/bin/env bash
# stream_logs.sh – Farbiges tail -f auf alle *.log-Dateien
#                  ohne externe Abhängigkeit (inotify → optional)
# ©2025  Kai / ChatGPT

set -euo pipefail
shopt -s nullglob          # Pattern ohne Treffer ⇒ leeres Array

LOG_DIR="logs"; REFRESH=2; NO_COLOR=0
while [[ $# -gt 0 ]]; do
  case $1 in
    -d|--dir)     LOG_DIR=$2;    shift;;
    -r|--refresh) REFRESH=$2;    shift;;
    --no-color)   NO_COLOR=1;;
  esac; shift
done
[[ -d $LOG_DIR ]] || { echo "[stream_logs] no log dir '$LOG_DIR'" >&2; exit 1; }

declare -A COL MAP                   # COL[filename]=ansi-colour
palette=(31 32 33 34 35 36 91 92 93 94 95 96)

_pick_colour(){                      # round-robin Farbwahl
  [[ $NO_COLOR == 1 ]] && { echo ""; return; }
  local f=$1
  [[ -z ${COL[$f]+x} ]] && COL[$f]=${palette[$(( ${#COL[@]} % ${#palette[@]} ))]}
  echo "${COL[$f]}"
}

_tail_file(){                        # $1 = voller Pfad
  local FP=$1 FN=${FP##*/}; [[ $FN == "stream.log" ]] && return
  [[ -n ${MAP[$FP]+x} ]] && return   # bereits aktiv
  MAP[$FP]=1

  local col=$(_pick_colour "$FN"); local pre="" post=""
  [[ -n $col ]] && { pre="\e[${col}m"; post="\e[0m"; }

  tail -n20 -F "$FP" 2>/dev/null | \
    while IFS= read -r line; do
      [[ -z $line ]] && continue
      printf '%s[%s] %s%s\n' "$pre" "$FN" "$line" "$post"
    done &
}

# bestehende Logs anhängen
for f in "$LOG_DIR"/*.log; do _tail_file "$f"; done

# Datei-Ergänzungen: inotify oder Polling
if command -v inotifywait &>/dev/null; then
  inotifywait -mq -e create --format '%w%f' "$LOG_DIR" | \
    while read -r nf; do [[ $nf == *.log ]] && _tail_file "$nf"; done &
else
  echo "[stream_logs] no inotifywait – polling ${REFRESH}s" >&2
  while sleep "$REFRESH"; do
    for f in "$LOG_DIR"/*.log; do _tail_file "$f"; done
  done &
fi
wait
