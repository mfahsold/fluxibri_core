#!/usr/bin/env bash
set -euo pipefail

# t14s-x1e-stabilize.sh
#
# Purpose:
#   Stabilize Lenovo ThinkPad T14s Gen 6 (Snapdragon X Elite) Linux enablement by
#   installing the Ubuntu Concept X1E kernel track and Qualcomm firmware tooling.
#
# Usage:
#   bash scripts/ops/t14s-x1e-stabilize.sh --plan
#   sudo bash scripts/ops/t14s-x1e-stabilize.sh --apply
#
# Notes:
#   - This script never removes your currently running kernel.
#   - Reboot is required after successful apply.

MODE="plan"
if [[ "${1:-}" == "--apply" ]]; then
  MODE="apply"
fi

PPA_URL="ppa:ubuntu-concept/x1e"

KERNEL_PACKAGES_PREFERRED=(
  linux-meta-qcom-x1e
  linux-qcom-x1e
)

ENABLEMENT_PACKAGES=(
  ubuntu-x1e-settings
  qcom-firmware-extract
  hexagonrpcd
  libhexagonrpc0.3
  linux-firmware
)

DROID_JUICER_UNITS=(
  droid-juicer.service
  droid.juicer.service
)

QCOM_FIRMWARE_EXTRACT_TIMEOUT="${QCOM_FIRMWARE_EXTRACT_TIMEOUT:-10m}"

_device_tree_model() {
  if [[ -r /proc/device-tree/model ]]; then
    tr -d '\0' </proc/device-tree/model
    return
  fi

  echo "unknown"
}

_is_known_qcom_extractor_match_bug() {
  local model
  model="$(_device_tree_model)"
  [[ "${model}" == "Lenovo ThinkPad T14s Gen 6 (LCD)" ]]
}

_print_header() {
  printf "\n== %s ==\n" "$1"
}

_require_root_for_apply() {
  if [[ "${MODE}" == "apply" && "${EUID}" -ne 0 ]]; then
    echo "ERROR: --apply requires root. Run with sudo."
    exit 1
  fi
}

_cmd_exists() {
  command -v "$1" >/dev/null 2>&1
}

_pkg_exists() {
  apt-cache show "$1" >/dev/null 2>&1
}

_resolve_kernel_packages() {
  local resolved=()
  local pkg
  for pkg in "${KERNEL_PACKAGES_PREFERRED[@]}"; do
    if _pkg_exists "${pkg}"; then
      resolved+=("${pkg}")
    fi
  done

  if [[ "${#resolved[@]}" -eq 0 ]]; then
    echo "ERROR: No qcom-x1e kernel package candidate found in apt metadata."
    exit 1
  fi

  printf '%s\n' "${resolved[@]}"
}

_show_baseline() {
  _print_header "Baseline"
  uname -a
  printf "\nInstalled relevant packages:\n"
  dpkg -l | rg -i 'linux-qcom-x1e|linux-meta-qcom-x1e|ubuntu-x1e-settings|qcom-firmware-extract|hexagonrpcd|libhexagonrpc|linux-firmware|fwupd' || true
}

_ensure_ppa() {
  _print_header "Repository"
  if grep -R "ppa.launchpadcontent.net/ubuntu-concept/x1e" /etc/apt/sources.list /etc/apt/sources.list.d/* >/dev/null 2>&1; then
    echo "PPA already configured"
    return
  fi

  if [[ "${MODE}" == "plan" ]]; then
    echo "Would add PPA: ${PPA_URL}"
  else
    add-apt-repository -y "${PPA_URL}"
  fi
}

_apt_update() {
  _print_header "APT update"
  if [[ "${MODE}" == "plan" ]]; then
    echo "Would run: apt update"
  else
    apt update -y
  fi
}

_show_candidates() {
  _print_header "Package candidates"
  apt-cache policy linux-meta-qcom-x1e linux-qcom-x1e ubuntu-x1e-settings qcom-firmware-extract hexagonrpcd libhexagonrpc0.3 linux-firmware | sed -n '1,260p'
}

_install_packages() {
  _print_header "Install packages"
  local kernel_pkgs install_list
  mapfile -t kernel_pkgs < <(_resolve_kernel_packages)
  install_list="${kernel_pkgs[*]} ${ENABLEMENT_PACKAGES[*]}"
  if [[ "${MODE}" == "plan" ]]; then
    echo "Would run: apt install -y ${install_list}"
  else
    apt install -y ${install_list}
  fi
}

_mask_droid_juicer_units() {
  _print_header "Disable boot-time droid-juicer"

  if ! _cmd_exists systemctl; then
    echo "systemctl not available; skipping droid-juicer masking"
    return
  fi

  local unit
  for unit in "${DROID_JUICER_UNITS[@]}"; do
    if [[ "${MODE}" == "plan" ]]; then
      echo "Would run: systemctl mask --now ${unit}"
      continue
    fi

    if systemctl list-unit-files --no-pager | rg -q "^${unit}[[:space:]]"; then
      systemctl mask --now "${unit}" || true
    fi
  done
}

_run_qcom_firmware_extract() {
  _print_header "Qualcomm firmware extraction"
  if ! _cmd_exists qcom-firmware-extract; then
    echo "qcom-firmware-extract not found (package may not be installed yet)."
    return
  fi

  if [[ "${MODE}" == "plan" ]]; then
    echo "Would run: timeout --foreground ${QCOM_FIRMWARE_EXTRACT_TIMEOUT} qcom-firmware-extract"
  else
    # droid-juicer's boot unit can block startup for a long time while showing
    # "Extracting binary firmware...". Keep extraction as a bounded, manual step.
    local extractor_output extractor_rc
    set +e
    extractor_output="$(timeout --foreground "${QCOM_FIRMWARE_EXTRACT_TIMEOUT}" qcom-firmware-extract 2>&1)"
    extractor_rc=$?
    set -e

    if [[ ${extractor_rc} -ne 0 ]]; then
      printf '%s\n' "${extractor_output}"

      if [[ "${extractor_output}" == *"Device is currently not supported"* ]] && _is_known_qcom_extractor_match_bug; then
        echo "NOTE: qcom-firmware-extract has a known device matcher bug on Lenovo ThinkPad T14s Gen 6 (LCD)."
        echo "Keep droid-juicer masked; no boot-time extraction should be re-enabled on this host."
        echo "Use the Lenovo/vendor firmware path if firmware updates are needed."
        return
      fi

      echo "WARNING: qcom-firmware-extract did not complete successfully."
      echo "If this timed out or reported unsupported hardware, keep droid-juicer masked and use the Lenovo vendor firmware path instead."
    fi
  fi
}

_fwupd_check() {
  _print_header "fwupd status"
  if ! _cmd_exists fwupdmgr; then
    echo "fwupdmgr not installed; skipping LVFS check"
    return
  fi

  if [[ "${MODE}" == "plan" ]]; then
    echo "Would run: fwupdmgr refresh --force && fwupdmgr get-updates"
  else
    fwupdmgr refresh --force || true
    fwupdmgr get-updates || true
  fi
}

_post_verify() {
  _print_header "Post-check"
  echo "Current kernel: $(uname -r)"
  echo "Installed kernel images:"
  dpkg -l | awk '/linux-image-.*qcom-x1e/ {print $2, $3}' || true

  echo
  echo "After reboot, verify with:"
  echo "  uname -r"
  echo "  journalctl -b -k --no-pager | rg -i 'battmgr|ps883x|ucsi|charging|retimer'"
  echo "  ls -la /lib/firmware/qcom/x1e* 2>/dev/null | head"
  echo "  systemctl status hexagonrpcd --no-pager"
}

main() {
  _require_root_for_apply
  _show_baseline
  _ensure_ppa
  _apt_update
  _show_candidates
  _install_packages
  _mask_droid_juicer_units
  _run_qcom_firmware_extract
  _fwupd_check
  _post_verify

  _print_header "Done"
  if [[ "${MODE}" == "plan" ]]; then
    echo "Plan generated. Execute with: sudo bash $0 --apply"
  else
    echo "Apply finished. Reboot recommended."
  fi
}

main "$@"
