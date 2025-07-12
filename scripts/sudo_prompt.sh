#!/usr/bin/env bash
# Request sudo privileges when not running as root
set -euo pipefail

require_sudo() {
  if [[ $(id -u) -ne 0 ]]; then
    if command -v sudo >/dev/null; then
      sudo -v
    else
      echo "✗ sudo not found" >&2
      return 1
    fi
  fi
}
