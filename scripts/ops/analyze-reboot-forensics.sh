#!/usr/bin/env bash
set -euo pipefail

BASE_DIR="/var/log/fluxibri/boot-forensics"
TARGET_DIR="${1:-latest}"

if [[ ! -d "${BASE_DIR}" ]]; then
  echo "No forensics directory found: ${BASE_DIR}"
  exit 1
fi

if [[ ! -r "${BASE_DIR}" ]]; then
  echo "Forensics directory is not readable (${BASE_DIR}). Run with sudo."
  exit 1
fi

if [[ "${TARGET_DIR}" == "latest" ]]; then
  TARGET_DIR="$(ls -1dt "${BASE_DIR}"/* 2>/dev/null | head -1 || true)"
fi

if [[ -z "${TARGET_DIR}" || ! -d "${TARGET_DIR}" ]]; then
  echo "No valid snapshot directory found."
  exit 1
fi

if [[ ! -r "${TARGET_DIR}" ]]; then
  echo "Snapshot directory is not readable (${TARGET_DIR}). Run with sudo."
  exit 1
fi

KERNEL_LOG="${TARGET_DIR}/kernel_prev_boot.log"
JOURNAL_LOG="${TARGET_DIR}/journal_prev_boot.log"

if [[ ! -f "${KERNEL_LOG}" && ! -f "${JOURNAL_LOG}" ]]; then
  echo "Snapshot missing expected logs in ${TARGET_DIR}"
  exit 1
fi

echo "== Fluxibri Reboot Forensics Summary =="
echo "snapshot: ${TARGET_DIR}"
echo

report_pattern() {
  local label="$1"
  local pattern="$2"
  local count=0

  if [[ -f "${KERNEL_LOG}" ]]; then
    count=$((count + $(grep -Eic "${pattern}" "${KERNEL_LOG}" || true)))
  fi
  if [[ -f "${JOURNAL_LOG}" ]]; then
    count=$((count + $(grep -Eic "${pattern}" "${JOURNAL_LOG}" || true)))
  fi

  printf "%-24s %s\n" "${label}:" "${count}"
}

report_pattern "GPU lockup/hang" "gpu lockup|hangcheck|recover_worker|msm_dpu|adreno|gmu"
report_pattern "Kernel panic/oops" "kernel panic|Oops:|BUG:|general protection fault"
report_pattern "OOM events" "out of memory|oom-killer|Killed process"
report_pattern "Watchdog resets" "watchdog|hard LOCKUP|soft lockup"
report_pattern "Thermal/power" "thermal|overheat|power.*fail|brownout"
report_pattern "Storage I/O" "I/O error|nvme.*error|blk_update_request"

echo
if [[ -f "${KERNEL_LOG}" ]]; then
  echo "-- Last kernel critical lines --"
  grep -Ei "gpu lockup|hangcheck|recover_worker|kernel panic|oom|watchdog|thermal|I/O error|nvme" "${KERNEL_LOG}" | tail -20 || true
fi

echo
if [[ -f "${JOURNAL_LOG}" ]]; then
  echo "-- Last journal critical lines --"
  grep -Ei "gpu lockup|hangcheck|recover_worker|kernel panic|oom|watchdog|thermal|I/O error|nvme|reboot|shutdown" "${JOURNAL_LOG}" | tail -20 || true
fi
