#!/usr/bin/env bash
set -euo pipefail

MODE="apply"
if [[ "${1:-}" == "--status" ]]; then
  MODE="status"
fi

JOURNALD_DROPIN_DIR="/etc/systemd/journald.conf.d"
JOURNALD_DROPIN_FILE="${JOURNALD_DROPIN_DIR}/90-fluxibri-reboot-forensics.conf"
FORENSICS_SCRIPT="/usr/local/sbin/fluxibri-capture-previous-boot.sh"
FORENSICS_OUT_DIR="/var/log/fluxibri/boot-forensics"
SERVICE_FILE="/etc/systemd/system/fluxibri-boot-forensics.service"

show_status() {
  echo "== journald drop-in =="
  if [[ -f "${JOURNALD_DROPIN_FILE}" ]]; then
    cat "${JOURNALD_DROPIN_FILE}"
  else
    echo "missing: ${JOURNALD_DROPIN_FILE}"
  fi

  echo
  echo "== boot-forensics service =="
  systemctl is-enabled fluxibri-boot-forensics.service 2>/dev/null || true
  systemctl is-active fluxibri-boot-forensics.service 2>/dev/null || true

  echo
  echo "== journal usage =="
  journalctl --disk-usage || true

  echo
  echo "== recent forensics snapshots =="
  ls -1t "${FORENSICS_OUT_DIR}" 2>/dev/null | head -5 || true
}

if [[ "${MODE}" == "status" ]]; then
  show_status
  exit 0
fi

if [[ "${EUID}" -ne 0 ]]; then
  echo "Run as root: sudo $0 [--status]"
  exit 1
fi

install -d -m 0755 "${JOURNALD_DROPIN_DIR}"
cat > "${JOURNALD_DROPIN_FILE}" <<'EOF'
[Journal]
Storage=persistent
SystemMaxUse=2G
RuntimeMaxUse=512M
MaxRetentionSec=30day
RateLimitIntervalSec=0
RateLimitBurst=0
ForwardToSyslog=no
EOF

install -d -m 0755 "/usr/local/sbin"
cat > "${FORENSICS_SCRIPT}" <<'EOF'
#!/usr/bin/env bash
set -euo pipefail

OUT_DIR="/var/log/fluxibri/boot-forensics"
TS="$(date +%Y%m%d-%H%M%S)"
DEST="${OUT_DIR}/${TS}"

install -d -m 0750 "${DEST}"

journalctl -b -1 --no-pager > "${DEST}/journal_prev_boot.log" 2>&1 || true
journalctl -k -b -1 --no-pager > "${DEST}/kernel_prev_boot.log" 2>&1 || true
journalctl -b --no-pager > "${DEST}/journal_current_boot.log" 2>&1 || true

dmesg -T > "${DEST}/dmesg_current.log" 2>&1 || true
systemctl --failed > "${DEST}/systemd_failed_units.log" 2>&1 || true
uptime > "${DEST}/uptime.txt" 2>&1 || true
who -b > "${DEST}/last_boot.txt" 2>&1 || true

# Keep latest 20 snapshots
ls -1dt "${OUT_DIR}"/* 2>/dev/null | tail -n +21 | xargs -r rm -rf
EOF
chmod 0750 "${FORENSICS_SCRIPT}"

cat > "${SERVICE_FILE}" <<'EOF'
[Unit]
Description=Fluxibri boot forensics snapshot
After=multi-user.target
Wants=multi-user.target

[Service]
Type=oneshot
ExecStart=/usr/local/sbin/fluxibri-capture-previous-boot.sh

[Install]
WantedBy=multi-user.target
EOF

systemctl daemon-reload
systemctl restart systemd-journald
systemctl enable --now fluxibri-boot-forensics.service

# Run once immediately to capture the current post-incident state
/usr/local/sbin/fluxibri-capture-previous-boot.sh

echo "Applied successfully. Current status:"
show_status
