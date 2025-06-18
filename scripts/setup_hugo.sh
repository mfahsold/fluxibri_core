#!/usr/bin/env bash
# Install hugo via apt or instruct manual installation
set -euo pipefail

if command -v hugo >/dev/null; then
  echo "hugo already installed"
  exit 0
fi

if command -v apt-get >/dev/null; then
  echo "Installing hugo via apt" >&2
  sudo apt-get update -y
  sudo apt-get install -y hugo
else
  echo "❌ hugo not found and automatic install not supported." >&2
  echo "    Install Hugo manually from https://gohugo.io/" >&2
  exit 1
fi

hugo version
