#!/usr/bin/env bash
# Ensure go-llama.cpp sources are present under third_party.
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."

DST=third_party/go-llama.cpp
SNAPSHOT=third_party/go-llama.cpp.tar.gz
MIRROR=${LLAMA_MIRROR:-}

if [[ -f "$DST/go.mod" ]]; then
  exit 0
fi

if [[ -f "$SNAPSHOT" ]]; then
  echo "▶ Unpacking go-llama.cpp snapshot"
  tar -xzf "$SNAPSHOT" -C third_party
elif [[ -n "$MIRROR" ]]; then
  echo "▶ Downloading go-llama.cpp from $MIRROR"
  curl -L "$MIRROR" -o "$SNAPSHOT"
  tar -xzf "$SNAPSHOT" -C third_party
else
  echo "▶ Cloning go-llama.cpp from GitHub"
  git clone --depth=1 https://github.com/go-skynet/go-llama.cpp.git "$DST"
  git -C "$DST" submodule update --init --depth=1 llama.cpp
fi
