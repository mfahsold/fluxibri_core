#!/usr/bin/env bash
set -euo pipefail

# t14s-x1e-firmware-extract-workaround.sh
#
# Purpose:
#   Run qcom-firmware-extract on Lenovo ThinkPad T14s Gen 6 LCD variants where
#   the packaged matcher only accepts the non-LCD model string.
#
# Usage:
#   bash scripts/ops/t14s-x1e-firmware-extract-workaround.sh --verify
#   sudo bash scripts/ops/t14s-x1e-firmware-extract-workaround.sh --apply
#   sudo bash scripts/ops/t14s-x1e-firmware-extract-workaround.sh --apply --search-path /mnt/windows/Windows/System32/DriverStore/FileRepository

MODE="verify"
SEARCH_PATH=""

while [[ $# -gt 0 ]]; do
  case "$1" in
    --apply)
      MODE="apply"
      shift
      ;;
    --verify)
      MODE="verify"
      shift
      ;;
    --search-path)
      SEARCH_PATH="${2:-}"
      shift 2
      ;;
    *)
      echo "ERROR: Unknown argument: $1" >&2
      exit 1
      ;;
  esac
done

_device_model() {
  tr -d '\0' </proc/device-tree/model
}

_require_root_for_apply() {
  if [[ "${MODE}" == "apply" && "${EUID}" -ne 0 ]]; then
    echo "ERROR: --apply requires root. Run with sudo."
    exit 1
  fi
}

_check_prereqs() {
  if [[ ! -x /usr/sbin/qcom-firmware-extract ]]; then
    echo "ERROR: /usr/sbin/qcom-firmware-extract not found."
    exit 1
  fi
}

_show_status() {
  echo "Model: $(_device_model)"
  if [[ -d /lib/firmware/qcom/x1e80100/LENOVO/21N1 ]]; then
    echo "Firmware dir present: /lib/firmware/qcom/x1e80100/LENOVO/21N1"
    find /lib/firmware/qcom/x1e80100/LENOVO/21N1 -maxdepth 1 \( -type f -o -type l \) | sed -n '1,20p'
  else
    echo "Firmware dir missing: /lib/firmware/qcom/x1e80100/LENOVO/21N1"
  fi
}

_run_patched_extractor() {
  local temp_script
  temp_script="$(mktemp /tmp/qcom-firmware-extract.XXXXXX)"
  cp /usr/sbin/qcom-firmware-extract "${temp_script}"
  chmod 0755 "${temp_script}"

  perl -0pi -e 's/"Lenovo ThinkPad T14s Gen 6"\)\n\t\tdevice_path="x1e80100\/LENOVO\/21N1"/"Lenovo ThinkPad T14s Gen 6"|"Lenovo ThinkPad T14s Gen 6 \(LCD\)"\)\n\t\tdevice_path="x1e80100\/LENOVO\/21N1"/g' "${temp_script}"

  trap 'rm -f "${temp_script}"' EXIT

  if [[ -n "${SEARCH_PATH}" ]]; then
    "${temp_script}" -d "${SEARCH_PATH}"
  else
    "${temp_script}"
  fi
}

main() {
  _require_root_for_apply
  _check_prereqs
  _show_status

  if [[ "$(_device_model)" != "Lenovo ThinkPad T14s Gen 6 (LCD)" ]]; then
    echo "NOTE: This workaround is targeted at Lenovo ThinkPad T14s Gen 6 (LCD)."
    echo "If your model string differs, prefer the packaged qcom-firmware-extract directly."
  fi

  if [[ "${MODE}" == "verify" ]]; then
    echo
    echo "Verification only."
    echo "To run the patched extractor: sudo bash $0 --apply"
    if [[ -n "${SEARCH_PATH}" ]]; then
      echo "Search path override: ${SEARCH_PATH}"
    fi
    exit 0
  fi

  echo
  echo "Running patched qcom-firmware-extract..."
  _run_patched_extractor
  echo
  echo "Done. Reboot recommended if new firmware was installed."
}

main