#!/usr/bin/env bash
# Install Fluxibri's workstation services and reference clients.
set -euo pipefail

repo=$(cd "$(dirname "$0")" && pwd)
cd "$repo"

say()  { printf '\n\033[1m%s\033[0m\n' "$1"; }
step() { printf '  %s\n' "$1"; }

usage() {
  printf '%s\n' 'Usage: bash install.sh [--check | --core | --dry-run | --no-start]' \
    '  --check     Check workstation requirements without making changes.' \
    '  --core      Set up the clients and services without preparing models or speech.' \
    '  --dry-run   Show the core setup commands without writing files or starting services.' \
    '  --no-start  Write the core installation without starting services or opening the app.'
}

if [[ $# -gt 1 ]]; then
  usage >&2
  exit 2
fi

case "${1:-}" in
  ""|--check|--core|--dry-run|--no-start) ;;
  -h|--help) usage; exit 0 ;;
  *) usage >&2; exit 2 ;;
esac

if [[ "$(uname)" != "Darwin" ]]; then
  say "This installer is for macOS on Apple Silicon."
  step "On Jetson or Raspberry Pi, use make install-jetson or make install-pi."
  exit 1
fi
if ! command -v python3 >/dev/null; then
  say "Python 3 is required."
  step "Run xcode-select --install and then run this installer again."
  exit 1
fi

python3 scripts/setup.py --check-install
if [[ "${1:-}" == "--check" ]]; then
  exit 0
fi

say "Install Fluxibri"
case "${1:-}" in
  --dry-run|--no-start)
    python3 scripts/setup.py --install-gate --core "$1"
    exit 0
    ;;
  --core)
    python3 scripts/setup.py --install-gate --core
    ;;
  "")
    step "The default local model pack needs about 8 GB of disk space."
    python3 scripts/setup.py --install-gate --prepare-model
    ;;
esac

if [[ $# -eq 0 ]]; then
  say "Voice client"
  if python3 scripts/setup_voice.py; then
    if command -v swiftc >/dev/null 2>&1; then
      make voice-client || step "Retry the native client build with make voice-client."
    else
      step "Install the Xcode command line tools, then run make voice-client."
    fi
  else
    step "Retry voice setup with make setup-voice."
  fi
fi

say "Check the installation"
python3 scripts/doctor.py || step "See the checks above for any components that need setup."

say "Start using Fluxibri"
if [[ -d "$HOME/Applications/Fluxibri.app" ]]; then
  step "Click Fluxibri in the menu bar. If the icon is missing, run:"
  step 'open "$HOME/Applications/Fluxibri.app"'
fi
step "Open a new Terminal window and run fluxibri. Press 5 for the quick guide."
step "If the command is missing, run:"
step '"$HOME/.local/bin/fluxibri"'
step "Use fluxibri status to check the energy decision or fluxibri doctor for service checks."
