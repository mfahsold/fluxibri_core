#!/usr/bin/env bash
# Install Fluxibri's workstation services and reference clients.
set -euo pipefail

repo=$(cd "$(dirname "$0")" && pwd)
cd "$repo"

say()  { printf '\n\033[1m%s\033[0m\n' "$1"; }
step() { printf '  %s\n' "$1"; }

say "Install Fluxibri"
step "Set up Powergate, the demo plant, the session service, and the local clients."
step "The services run in your macOS user account."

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

say "1. Gate, session service, menu-bar app, and optional model"
step "The default local model pack needs about 8 GB of disk space."
python3 scripts/setup.py --install-gate --prepare-model

say "2. Voice client"
if python3 scripts/setup_voice.py; then
  if command -v swiftc >/dev/null 2>&1; then
    make voice-client || step "Retry the native client build with make voice-client."
  else
    step "Install the Xcode command line tools, then run make voice-client."
  fi
else
  step "Retry voice setup with make setup-voice."
fi

say "3. Check the installation"
python3 scripts/doctor.py || step "See the checks above for any components that need setup."

step "Open a new terminal and run fluxibri, or click the sun icon in the menu bar."
step "To speak, run fluxibri voice. To check the services again, run fluxibri doctor."
step "The demo plant simulates solar conditions. Set ENERGY_ENDPOINT in"
step "~/.fluxibri/powergate.env to connect a real exporter."
