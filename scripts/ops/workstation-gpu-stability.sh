#!/usr/bin/env bash
# workstation-gpu-stability.sh — Qualcomm Adreno GPU lockup mitigations
#
# TARGET: codeai-ThinkPad-T14s-Gen-6 (Qualcomm Snapdragon X Elite, ARM64, Ubuntu 25.10)
# PROBLEM: msm_dpu GPU lockups (hangcheck) under sustained Wayland compositor load
#          → hard reboots observed (~93 lockup events per boot session)
#
# ARCHITECTURE NOTE:
#   This node is Wayland-only by design — no Xorg DDX driver exists for the Adreno GPU.
#   GDM3 WaylandEnable=false has NO EFFECT without an installed Xorg + xsession files.
#   Valid mitigations are compositor-level, not session-type switches.
#
# MITIGATIONS APPLIED BY THIS SCRIPT:
#   1. GNOME animation disable      — primary, immediate, zero cost, per-system
#   2. GDM3 WaylandEnable cleanup   — reverting the ineffective previous config
#   3. (Optional) Software rendering — deeper, performance-impacting, opt-in
#
# USAGE:
#   sudo bash workstation-gpu-stability.sh          # apply
#   bash workstation-gpu-stability.sh --status      # show current state
#   sudo bash workstation-gpu-stability.sh --revert # undo all changes
#   sudo bash workstation-gpu-stability.sh --deep   # apply + LIBGL_ALWAYS_SOFTWARE
#
set -euo pipefail

MODE="apply"
case "${1:-}" in
  --status) MODE="status" ;;
  --revert) MODE="revert" ;;
  --deep)   MODE="deep"   ;;
esac

GDM_CUSTOM_CONF="/etc/gdm3/custom.conf"
DCONF_DB_DIR="/etc/dconf/db/local.d"
DCONF_LOCK_DIR="/etc/dconf/db/local.d/locks"
DCONF_PROFILE="/etc/dconf/profile/user"
BACKUP_DIR="/var/backups/fluxibri-gpu-stability"
MARKER_FILE="${BACKUP_DIR}/applied.marker"
ENV_FILE="/etc/environment"

# ---------------------------------------------------------------------------
status() {
  echo "== Fluxibri GPU Stability Status =="

  echo "-- Session --"
  echo "booted:  $(uptime -s)"
  echo "session: ${XDG_SESSION_TYPE:-unknown}"
  echo "kernel:  $(uname -r)"

  echo
  echo "-- GNOME animations (system dconf) --"
  if [[ -f "${DCONF_DB_DIR}/50-fluxibri-gpu-stability" ]]; then
    grep enable-animations "${DCONF_DB_DIR}/50-fluxibri-gpu-stability" 2>/dev/null || echo "key not set"
  else
    echo "dconf override not applied"
  fi
  echo -n "  user gsettings: "
  gsettings get org.gnome.desktop.interface enable-animations 2>/dev/null || echo "N/A"

  echo
  echo "-- Software rendering (${ENV_FILE}) --"
  grep 'LIBGL_ALWAYS_SOFTWARE' "${ENV_FILE}" 2>/dev/null || echo "not set (hardware acceleration active)"

  echo
  echo "-- GDM3 WaylandEnable --"
  if [[ -f "${GDM_CUSTOM_CONF}" ]]; then
    grep -E '^#?WaylandEnable=' "${GDM_CUSTOM_CONF}" || echo "WaylandEnable not set (default: Wayland enabled)"
  fi

  echo
  echo "-- GPU lockup events (current boot) --"
  local count
  count=$(journalctl -b --no-pager 2>/dev/null | grep -cEi 'hangcheck detected gpu lockup|msm_dpu.*hangcheck|gpu lockup rb' || true)
  echo "  GPU lockup count: ${count}"
  journalctl -b --no-pager 2>/dev/null | grep -Ei 'hangcheck detected gpu lockup|gpu lockup rb' | tail -5 || true

  echo
  echo "-- Applied marker --"
  if [[ -f "${MARKER_FILE}" ]]; then
    cat "${MARKER_FILE}"
  else
    echo "not applied by this script"
  fi
}

# ---------------------------------------------------------------------------
_require_root() {
  if [[ "${EUID}" -ne 0 ]]; then
    echo "ERROR: Run as root — sudo $0 ${1:-}"
    exit 1
  fi
}

_apply_dconf() {
  install -d -m 0755 "${DCONF_DB_DIR}"
  install -d -m 0755 "${DCONF_LOCK_DIR}"

  cat > "${DCONF_DB_DIR}/50-fluxibri-gpu-stability" << 'EOF'
# Fluxibri GPU stability: reduce Adreno GPU compositor load
[org/gnome/desktop/interface]
enable-animations=false
EOF

  # Ensure dconf profile includes system-db:local
  if ! grep -q 'system-db:local' "${DCONF_PROFILE}" 2>/dev/null; then
    install -d "$(dirname "${DCONF_PROFILE}")"
    { cat "${DCONF_PROFILE}" 2>/dev/null || true; echo "system-db:local"; } \
      > "${DCONF_PROFILE}.tmp"
    mv "${DCONF_PROFILE}.tmp" "${DCONF_PROFILE}"
  fi

  dconf update
  echo "  [✓] GNOME animations disabled system-wide (dconf)"
}

_cleanup_gdm_waylandenable() {
  if [[ -f "${GDM_CUSTOM_CONF}" ]]; then
    if grep -q '^WaylandEnable=false' "${GDM_CUSTOM_CONF}"; then
      sed -i 's|^WaylandEnable=false|# WaylandEnable=false  # no-op: xorg not available on this ARM64 hardware|' \
        "${GDM_CUSTOM_CONF}"
      echo "  [✓] WaylandEnable=false commented out (ineffective without xorg install)"
    fi
  fi
}

# ---------------------------------------------------------------------------
apply() {
  _require_root
  install -d -m 0755 "${BACKUP_DIR}"

  echo "Applying GPU stability mitigations..."

  # 1. Clean up the ineffective GDM3 setting from previous attempt
  _cleanup_gdm_waylandenable

  # 2. Disable GNOME animations via system dconf
  _apply_dconf

  cat > "${MARKER_FILE}" << EOF
applied_at=$(date --iso-8601=seconds)
node=$(hostname)
mitigations=gnome-animations-disabled,gdm-wayland-cleanup
EOF

  echo ""
  echo "Applied. Changes take effect on next login/shell restart."
  echo "  → Log out and back in for dconf changes to propagate."
  echo "  → Monitor: bash $0 --status"
}

# ---------------------------------------------------------------------------
deep() {
  _require_root
  apply  # Include standard mitigations first

  # 3. Force software rendering (drastic — disables GPU acceleration entirely)
  if grep -q 'LIBGL_ALWAYS_SOFTWARE' "${ENV_FILE}" 2>/dev/null; then
    echo "  [=] LIBGL_ALWAYS_SOFTWARE already set"
  else
    cp -a "${ENV_FILE}" "${BACKUP_DIR}/environment.$(date +%Y%m%d-%H%M%S).bak"
    echo "LIBGL_ALWAYS_SOFTWARE=1" >> "${ENV_FILE}"
    echo "  [✓] Software rendering enabled (LIBGL_ALWAYS_SOFTWARE=1 in ${ENV_FILE})"
    echo "  [!] WARNING: GPU acceleration disabled — expect significant UI slowdown"
  fi

  sed -i "s|mitigations=.*|mitigations=gnome-animations-disabled,gdm-wayland-cleanup,software-rendering|" \
    "${MARKER_FILE}"

  echo ""
  echo "Deep mitigation applied. A full reboot is required for LIBGL_ALWAYS_SOFTWARE."
}

# ---------------------------------------------------------------------------
revert() {
  _require_root
  install -d -m 0755 "${BACKUP_DIR}"

  echo "Reverting GPU stability mitigations..."

  # Remove dconf override
  rm -f "${DCONF_DB_DIR}/50-fluxibri-gpu-stability"
  if command -v dconf &>/dev/null; then
    dconf update
    echo "  [✓] Removed dconf animation override"
  fi

  # Remove software rendering if applied
  if grep -q 'LIBGL_ALWAYS_SOFTWARE' "${ENV_FILE}" 2>/dev/null; then
    cp -a "${ENV_FILE}" "${BACKUP_DIR}/environment.pre-revert.$(date +%Y%m%d-%H%M%S).bak"
    sed -i '/^LIBGL_ALWAYS_SOFTWARE=/d' "${ENV_FILE}"
    echo "  [✓] Removed LIBGL_ALWAYS_SOFTWARE from ${ENV_FILE}"
  fi

  rm -f "${MARKER_FILE}"
  echo "Revert complete. Log out and back in to restore defaults."
}

# ---------------------------------------------------------------------------
case "${MODE}" in
  apply)  apply  ;;
  status) status ;;
  revert) revert ;;
  deep)   deep   ;;
  *)      echo "Usage: $0 [--status|--revert|--deep]"; exit 1 ;;
esac
