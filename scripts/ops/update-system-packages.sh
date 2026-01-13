#!/usr/bin/env bash
set -euo pipefail

# Update system packages on all cluster nodes
# Handles security updates and regular package updates
# Defaults target the local Fluxibri cluster

CONTROL_PLANE_HOSTS=(${CONTROL_PLANE_HOSTS:-"codeai@192.168.1.12"})
WORKER_HOSTS=(${WORKER_HOSTS:-"codeai@192.168.1.16" "codeai@192.168.1.17" "codeai@192.168.1.37" "codeai@192.168.1.157" "codeai@192.168.1.237" "codeai@192.168.1.240"})
JETSON_HOSTS=(${JETSON_HOSTS:-"codeaijetson@192.168.1.15"})

log_info() { echo "[INFO] $*"; }
log_success() { echo "[✓] $*"; }
log_warn() { echo "[⚠] $*"; }
log_error() { echo "[ERR] $*" >&2; }

update_host() {
  local host=$1
  local node_type=$2

  log_info "Updating $node_type node: $host"

  # Check if we can run sudo without password
  if ! ssh -q "$host" "sudo -n true" 2>/dev/null; then
    log_warn "Skipping $host - passwordless sudo not configured"
    return 0
  fi

  # Run system update
  if ssh -q "$host" "
    set -euo pipefail
    echo '[UPDATE] Running apt update...'
    sudo apt update -qq

    echo '[UPDATE] Checking for available upgrades...'
    UPGRADES=\$(apt list --upgradable 2>/dev/null | grep -c 'upgradable from' || echo '0')
    SECURITY=\$(apt list --upgradable 2>/dev/null | grep -c '\[security\]' || echo '0')

    TOOLS=\"tcpdump dnsutils net-tools jq curl git htop iotop sysstat ncdu fwupd ufw\"
    echo \"[INSTALL] Ensuring Tools are installed: \$TOOLS\"
    sudo apt install -y \$TOOLS

    if [ \"\$UPGRADES\" -gt 0 ] 2>/dev/null; then
      echo \"[UPDATE] Found \$UPGRADES packages to upgrade (\$SECURITY security updates)\"
      echo '[UPDATE] Running apt dist-upgrade...'
      sudo apt dist-upgrade -y
      echo '[UPDATE] Running apt autoremove...'
      sudo apt autoremove -y
      echo '[UPDATE] Running apt autoclean...'
      sudo apt autoclean
      echo \"[UPDATE] ✅ $host updated successfully\"

      # Check for Firmware Updates
      if command -v fwupdmgr &>/dev/null; then
          echo '[FIRMWARE] Checking for firmware updates...'
          sudo fwupdmgr refresh --force 2>/dev/null || true
          if sudo fwupdmgr get-updates &>/dev/null; then
             echo '[FIRMWARE] Installing available updates...'
             sudo fwupdmgr update -y 2>/dev/null || echo '[FIRMWARE] Update failed or required interaction'
          else
             echo '[FIRMWARE] No firmware updates found.'
          fi
      fi

      # Check if reboot is required

      if [ -f /var/run/reboot-required ]; then
        echo '[UPDATE] Reboot required after kernel/security updates'
        echo '[UPDATE] Scheduling reboot in 10 seconds...'
        sudo bash -c 'sleep 10 && reboot' &
      fi
    else
      echo '[UPDATE] No updates available'
    fi
  "; then
    log_success "$host updated successfully"
  else
    log_error "Failed to update $host"
    return 1
  fi
}

log_info "Starting system package updates on all cluster nodes..."
log_info "Control plane nodes: ${CONTROL_PLANE_HOSTS[*]}"
log_info "Worker nodes: ${WORKER_HOSTS[*]}"
log_info "Jetson nodes: ${JETSON_HOSTS[*]}"

# Update control plane nodes
for host in "${CONTROL_PLANE_HOSTS[@]}"; do
  update_host "$host" "control-plane" || log_warn "Control plane update failed for $host"
done

# Update worker nodes
for host in "${WORKER_HOSTS[@]}"; do
  update_host "$host" "worker" || log_warn "Worker update failed for $host"
done

# Update Jetson nodes
for host in "${JETSON_HOSTS[@]}"; do
  update_host "$host" "jetson" || log_warn "Jetson update failed for $host"
done

log_success "System package updates completed on all nodes"
log_info "Note: Some nodes may require reboot for kernel updates to take effect"