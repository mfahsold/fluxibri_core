#!/usr/bin/env bash
# Ensure go-llama.cpp sources are present under third_party.
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."

DST=third_party/go-llama.cpp
SNAPSHOT=third_party/go-llama.cpp.tar.gz
SHARE=${LLAMA_SHARE:-share/go-llama.cpp.tar.gz}
MIRROR=${LLAMA_MIRROR:-}
EXPECT_SHA=${LLAMA_CPP_SHA256:-}

verify_snapshot() {
  local sum
  if [[ -n $EXPECT_SHA ]]; then
    sum=$(sha256sum "$SNAPSHOT" | awk '{print $1}')
    if [[ $sum != "$EXPECT_SHA" ]]; then
      echo "❌ snapshot checksum mismatch: $sum" >&2
      return 1
    fi
    echo "✅ snapshot verified"
  else
    sha256sum "$SNAPSHOT"
  fi
}

if [[ -f "$DST/go.mod" ]]; then
  exit 0
fi

if [[ -d "$DST" ]]; then
  # remove vendored placeholder so we can clone the full repo
  rm -rf "$DST"
fi

if [[ -f "$SNAPSHOT" ]]; then
  echo "▶ Unpacking go-llama.cpp snapshot"
  verify_snapshot || exit 1
  tar -xzf "$SNAPSHOT" -C third_party
elif [[ -f "$SHARE" ]]; then
  echo "▶ Using shared snapshot from $SHARE"
  cp "$SHARE" "$SNAPSHOT"
  verify_snapshot || exit 1
  tar -xzf "$SNAPSHOT" -C third_party
elif [[ -n "$MIRROR" ]]; then
  echo "▶ Downloading go-llama.cpp from $MIRROR"
  curl -L "$MIRROR" -o "$SNAPSHOT"
  verify_snapshot || exit 1
  tar -xzf "$SNAPSHOT" -C third_party
  mkdir -p "$(dirname "$SHARE")"
  cp "$SNAPSHOT" "$SHARE"
else
  echo "▶ Cloning go-llama.cpp from GitHub"
  git clone --depth=1 https://github.com/go-skynet/go-llama.cpp.git "$DST"
  GO_LLAMA_REV=${GO_LLAMA_REV:-master}
  git -C "$DST" fetch origin "$GO_LLAMA_REV"
  git -C "$DST" checkout "$GO_LLAMA_REV"
  git -C "$DST" submodule update --init --depth=1 llama.cpp
  tar -czf "$SNAPSHOT" -C third_party go-llama.cpp
  verify_snapshot
  mkdir -p "$(dirname "$SHARE")"
  cp "$SNAPSHOT" "$SHARE"
fi
