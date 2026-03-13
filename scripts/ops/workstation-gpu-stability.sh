#!/usr/bin/env bash
set -euo pipefail

MODE="apply"
if [[ "${1:-}" == "--status" ]]; then
  MODE="status"
elif [[ "${1:-}" == "--revert" ]]; then
  MODE="revert"
fi

GDM_CUSTOM_CONF="/etc/gdm3/custom.conf"
BACKUP_DIR="/var/backups/fluxibri-gpu-stability"
MARKER_FILE="${BACKUP_DIR}/applied.marker"

status() {
  echo "== Fluxibri GPU Stability Status =="

  if [[ -f "${GDM_CUSTOM_CONF}" ]]; then
    echo "-- /etc/gdm3/custom.conf --"
    grep -E '^#?WaylandEnable=' "${GDM_CUSTOM_CONF}" || echo "WaylandEnable not set"
  else
    echo "Missing: ${GDM_CUSTOM_CONF}"
  fi

  echo
  echo "-- Boot/Session --"
  echo "booted: $(uptime -s)"
  echo "session: ${XDG_SESSION_TYPE:-unknown}"

  echo
  echo "-- Last GPU lockup lines (current boot) --"
  journalctl -b --no-pager 2>/dev/null | grep -Ei 'msm_dpu|hangcheck|gpu lockup|recover_worker|adreno|gmu' | tail -10 || true

  echo
  echo "-- Applied marker --"
  if [[ -f "${MARKER_FILE}" ]]; then
    cat "${MARKER_FILE}"
  else
    echo "not applied by this script"
  fi
}

apply() {
  if [[ "${EUID}" -ne 0 ]]; then
    echo "Run as root: sudo $0"
    exit 1
  fi

  if [[ ! -f "${GDM_CUSTOM_CONF}" ]]; then
    echo "Expected file not found: ${GDM_CUSTOM_CONF}"
    exit 1
  fi

  install -d -m 0755 "${BACKUP_DIR}"
  cp -a "${GDM_CUSTOM_CONF}" "${BACKUP_DIR}/custom.conf.$(date +%Y%m%d-%H%M%S).bak"

  # Ensure [daemon] section exists and force Xorg fallback
  if ! grep -q '^\[daemon\]' "${GDM_CUSTOM_CONF}"; then
    {
      echo "[daemon]"
      echo "WaylandEnable=false"
    } >> "${GDM_CUSTOM_CONF}"
  else
    if grep -q '^#\?WaylandEnable=' "${GDM_CUSTOM_CONF}"; then
      sed -i 's/^#\?WaylandEnable=.*/WaylandEnable=false/' "${GDM_CUSTOM_CONF}"
    else
      awk '
        BEGIN {done=0}
        /^\[daemon\]$/ {print; if (!done) {print "WaylandEnable=false"; done=1; next}}
        {print}
      ' "${GDM_CUSTOM_CONF}" > "${GDM_CUSTOM_CONF}.tmp"
      mv "${GDM_CUSTOM_CONF}.tmp" "${GDM_CUSTOM_CONF}"
    fi
  fi

  cat > "${MARKER_FILE}" <<EOF
applied_at=$(date --iso-8601=seconds)
node=$(hostname)
mitigation=force-xorg-wayland-disable
EOF

  echo "Applied GPU stability mitigation: WaylandEnable=false"
  echo "A reboot or GDM restart is required to fully take effect."
}

revert() {
  if [[ "${EUID}" -ne 0 ]]; then
    echo "Run as root: sudo $0 --revert"
    exit 1
  fi

  if [[ ! -f "${GDM_CUSTOM_CONF}" ]]; then
    echo "Expected file not found: ${GDM_CUSTOM_CONF}"
    exit 1
  fi

  install -d -m 0755 "${BACKUP_DIR}"
  cp -a "${GDM_CUSTOM_CONF}" "${BACKUP_DIR}/custom.conf.pre-revert.$(date +%Y%m%d-%H%M%S).bak"

  if grep -q '^WaylandEnable=false' "${GDM_CUSTOM_CONF}"; then
    sed -i 's/^WaylandEnable=false/#WaylandEnable=false/' "${GDM_CUSTOM_CONF}"
    echo "Reverted Wayland setting to default/commented state."
  else
    echo "No active WaylandEnable=false found; nothing to revert."
  fi

  rm -f "${MARKER_FILE}"
  echo "Revert complete. Reboot/login cycle required."
}

case "${MODE}" in
  apply) apply ;;
  status) status ;;
  revert) revert ;;
  *) echo "Usage: $0 [--status|--revert]"; exit 1 ;;
esac
