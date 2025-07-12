#!/usr/bin/env bash
# Ensure llama.cpp sources are present under third_party.
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."

DST=third_party/llama.cpp
SNAPSHOT=third_party/llama.cpp.tar.gz
SHARE=${LLAMA_SHARE:-share/llama.cpp.tar.gz}
MIRROR=${LLAMA_MIRROR:-}
EXPECT_SHA=${LLAMA_CPP_SHA256:-}

verify_snapshot() {
  local sum
  if [[ -n $EXPECT_SHA ]]; then
    sum=$(sha256sum "$SNAPSHOT" | awk '{print $1}')
    if [[ $sum != "$EXPECT_SHA" ]]; then
      echo "✗ snapshot checksum mismatch: $sum" >&2
      return 1
    fi
    echo "✓ snapshot verified"
  else
    sha256sum "$SNAPSHOT"
  fi
}

if [[ -d "$DST/.git" ]]; then
  # llama.cpp already cloned
  exit 0
fi

if [[ -d "$DST" ]]; then
  # remove vendored placeholder so we can clone or unpack
  rm -rf "$DST"
fi

if [[ -f "$SNAPSHOT" ]]; then
  echo "▶ Unpacking llama.cpp snapshot"
  verify_snapshot || exit 1
  tar -xzf "$SNAPSHOT" -C third_party
elif [[ -f "$SHARE" ]]; then
  echo "▶ Using shared snapshot from $SHARE"
  cp "$SHARE" "$SNAPSHOT"
  verify_snapshot || exit 1
  tar -xzf "$SNAPSHOT" -C third_party
elif [[ -n "$MIRROR" ]]; then
  echo "▶ Downloading llama.cpp from $MIRROR"
  curl -L "$MIRROR" -o "$SNAPSHOT"
  verify_snapshot || exit 1
  tar -xzf "$SNAPSHOT" -C third_party
  mkdir -p "$(dirname "$SHARE")"
  cp "$SNAPSHOT" "$SHARE"
else
  echo "▶ Cloning llama.cpp from GitHub"
  git clone --depth=1 https://github.com/ggerganov/llama.cpp.git "$DST"
  LLAMA_CPP_REV=${LLAMA_CPP_REV:-master}
  git -C "$DST" fetch origin "$LLAMA_CPP_REV"
  git -C "$DST" checkout "$LLAMA_CPP_REV"
  tar -czf "$SNAPSHOT" -C third_party llama.cpp
  verify_snapshot
  mkdir -p "$(dirname "$SHARE")"
  cp "$SNAPSHOT" "$SHARE"
fi
