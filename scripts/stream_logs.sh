#!/usr/bin/env bash
# stream_logs.sh – farbiger Live-Tail aller *.log-Dateien (inkl. späterer)

set -euo pipefail
LOG_DIR=${1:-logs}
[[ -d $LOG_DIR ]] || { echo "Verzeichnis $LOG_DIR existiert nicht." >&2; exit 1; }

palette=(31 32 33 34 35 36 91 92 93 94 95 96)
declare -gA COLOR        # globale assoziative Map (Datei → Farbe)
: "${COLOR_INIT:=}"      # verhindert 'unbound variable' bei set -u

pick() {                   # stabile Farbe je Dateiname
  local f=$1
  COLOR["$f"]=${COLOR["$f"]-${palette[${#COLOR[@]} % ${#palette[@]}]}}
  printf '%s' "${COLOR["$f"]}"
}

# existierende Logs sofort tailen
for f in "$LOG_DIR"/*.log; do [[ -e $f ]] && tail -n0 -F "$f" & done

# neue Logfiles per inotify (falls verfügbar)
if command -v inotifywait &>/dev/null; then
  inotifywait -mq -e create --format '%f' "$LOG_DIR" | while read -r nf; do
    [[ $nf == *.log ]] && tail -n0 -F "$LOG_DIR/$nf" &
  done &
fi

# Multiplex + Farb-Prefix
stdbuf -oL -eL tail -F "$LOG_DIR"/*.log 2>/dev/null | \
while IFS= read -r line; do
  [[ $line =~ ^==\> ]] && continue               # tail-Header
  file=${line%%:*}; file=${file##*/}
  msg=${line#*: }; [[ -z $msg ]] && continue
  printf '\e[%sm[%s] %s\e[0m\n' "$(pick "$file")" "$file" "$msg"
done
