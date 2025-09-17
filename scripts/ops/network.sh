#!/usr/bin/env bash
# Network diagnostics: ping and watch key hosts.
set -euo pipefail
script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$script_dir/../lib/common.sh"

usage() {
  cat <<'USAGE'
Usage: network.sh <command> [options]

Commands:
  check                    Ping configured hosts once (default router + NFS).
  watch [--log FILE]       Append timestamped reachability entries to a log file.
  help                     Show this message.

Environment:
  ROUTER_IP        Default 192.168.2.1
  NFS_SERVER_IP    Default 192.168.2.22
USAGE
}

hosts() {
  printf '%s\n%s\n' "${ROUTER_IP:-192.168.2.1}" "${NFS_SERVER_IP:-192.168.2.22}"
}

cmd_check() {
  local host
  for host in $(hosts); do
    flux_log_info "Ping $host"
    if ping -c4 "$host" >/dev/null 2>&1; then
      flux_log_success "$host reachable"
    else
      flux_log_warn "$host unreachable"
    fi
    echo
  done
}

cmd_watch() {
  local log_file=${LOG_FILE:-logs/net_watch.log}
  while [[ $# -gt 0 ]]; do
    case $1 in
      --log) log_file="$2"; shift ;;
      -h|--help) usage; return 0 ;;
      *) flux_die "Unknown option for network watch: $1" ;;
    esac
    shift
  done
  flux_ensure_dir "$(dirname "$log_file")"
  local host ts status
  for host in $(hosts); do
    ts=$(date '+%F %T')
    if ping -D -O -c1 "$host" >/dev/null 2>&1; then
      status=ok
    else
      status=fail
    fi
    printf '%s|%s|%s\n' "$ts" "$host" "$status" >>"$log_file"
  done
}

main() {
  local cmd=${1:-}
  [[ -z $cmd ]] && { usage >&2; exit 1; }
  shift || true
  case $cmd in
    check) cmd_check "$@" ;;
    watch) cmd_watch "$@" ;;
    help|-h|--help) usage ;;
    *) usage >&2; flux_die "Unknown network command: $cmd" ;;
  esac
}

main "$@"
