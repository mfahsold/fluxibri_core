#!/usr/bin/env bash
set -euo pipefail

say() { printf '%s\n' "$*"; }
section() { printf '\n== %s ==\n' "$*"; }

section "Host"
uname -a || true
say "uid=$(id -u) user=$(id -un) groups=$(id -nG)"

section "Device nodes (FastRPC / rpmsg)"
if ls -l /dev/fastrpc-* /dev/rpmsg_ctrl* >/dev/null 2>&1; then
  ls -l /dev/fastrpc-* /dev/rpmsg_ctrl* || true
else
  say "No /dev/fastrpc-* or /dev/rpmsg_ctrl* nodes found."
fi

section "Remote processors"
if compgen -G "/sys/class/remoteproc/remoteproc*/state" >/dev/null; then
  for f in /sys/class/remoteproc/remoteproc*/state; do
    say "${f}: $(cat "$f" 2>/dev/null || true)"
  done
else
  say "No /sys/class/remoteproc entries found."
fi

section "Packages"
if command -v hexagonrpcd >/dev/null 2>&1; then
  say "hexagonrpcd: installed"
else
  say "hexagonrpcd: not installed"
fi

dpkg -l | grep -E 'hexagonrpc|hexagonrpcd|libhexagonrpc' || true

section "Group access"
if getent group fastrpc >/dev/null 2>&1; then
  say "fastrpc group: $(getent group fastrpc)"
  if [[ $(id -u) -eq 0 ]]; then
    say "Running as root (group membership is not required for device access)."
  else
    if id -nG | tr ' ' '\n' | grep -qx fastrpc; then
      say "Current user is in group 'fastrpc' (non-root access to /dev/fastrpc-* should work)."
    else
      say "Current user is NOT in group 'fastrpc'. To enable non-root access:"
      say "  sudo usermod -aG fastrpc $(id -un)"
      say "  # then log out/in (or start a new shell with: newgrp fastrpc)"
    fi
  fi
else
  say "No 'fastrpc' group found. (Unexpected if hexagonrpcd is installed.)"
fi

section "Apt candidates"
if command -v apt-cache >/dev/null 2>&1; then
  apt-cache policy hexagonrpcd libhexagonrpc0.3 libhexagonrpc-dev | sed -n '1,200p' || true
fi

section "Service status (if installed)"
if command -v systemctl >/dev/null 2>&1; then
  systemctl status --no-pager hexagonrpcd.service || true
  section "Recent logs (hexagonrpcd)"
  journalctl -u hexagonrpcd.service --no-pager -n 200 || true
else
  say "systemctl not available in this environment."
fi

section "Kernel hints (best-effort)"
if [[ $(id -u) -eq 0 ]]; then
  dmesg --color=never | grep -iE 'fastrpc|remoteproc|cdsp|adsp|qcom-apm' | tail -n 200 || true
else
  say "Run as root to include dmesg hints: sudo $0"
fi

section "Next step"
cat <<'EOF'
To install the FastRPC userspace plumbing on Ubuntu (questing):

  sudo apt update
  sudo apt install -y hexagonrpcd libhexagonrpc0.3

Then re-run:

  ./scripts/npu/hexagonrpc_smoketest.sh
  sudo ./scripts/npu/hexagonrpc_smoketest.sh

If /dev/fastrpc-* remains root-only after install, we can inspect the udev rules
from the package (dpkg -L hexagonrpcd) and decide on a safe permissions/group setup.

If /dev/fastrpc-* is group-owned by 'fastrpc' but you still get permission errors,
add your user to the group and re-login:

  sudo usermod -aG fastrpc $USER

EOF
