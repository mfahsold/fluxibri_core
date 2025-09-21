#!/usr/bin/env bash
# setup_whisper_mini.sh — Fetch a small Whisper.cpp bundle and model for local STT
#
# This helper downloads a prebuilt whisper binary (from ggerganov/whisper.cpp
# releases) and a compact GGML model (from Hugging Face), writes reasonable
# defaults into .env.local and prints a short readiness summary.
#
# Defaults target a fast CPU‑only setup:
#  - binary:  whisper-v1.5.0 for the current arch
#  - model:   ggml-small.en-q5_1.bin
#  - audio:   16 kHz mono
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$script_dir/../lib/common.sh"
cd "$(flux_repo_root)"

WHISPER_VER=${WHISPER_VER:-v1.5.0}
MODEL_FILE=${WHISPER_MODEL_FILE:-ggml-small.en-q5_1.bin}
MODEL_URL=${WHISPER_MODEL_URL:-https://huggingface.co/ggerganov/whisper.cpp/resolve/main/${MODEL_FILE}}

arch=$(uname -m)
case "$arch" in
  x86_64)  asset_arch=linux-x86_64 ;;
  aarch64) asset_arch=linux-aarch64 ;;
  arm64)   asset_arch=linux-aarch64 ;;
  *)
    flux_log_warn "Unknown arch '$arch' – trying linux-x86_64 asset"
    asset_arch=linux-x86_64
    ;;
esac

base_dir="local_tools/whisper"
bin_dir="$base_dir/bin"
model_dir="$base_dir/models"
flux_ensure_dir "$bin_dir"
flux_ensure_dir "$model_dir"

tmpdir=$(mktemp -d)
cleanup() { rm -rf "$tmpdir"; }
trap cleanup EXIT

echo "▶ Downloading whisper binary ($WHISPER_VER, $asset_arch)"
url="https://github.com/ggerganov/whisper.cpp/releases/download/${WHISPER_VER}/whisper-${WHISPER_VER}-${asset_arch}.tar.gz"
tarball="$tmpdir/whisper.tar.gz"
if ! curl -fsSL "$url" -o "$tarball"; then
  flux_log_error "Failed to download $url"
  exit 1
fi
tar -xzf "$tarball" -C "$tmpdir"
found_bin=$(find "$tmpdir" -type f -name whisper -perm -u+x | head -n1 || true)
if [[ -z "$found_bin" ]]; then
  flux_log_error "whisper binary not found in archive"
  exit 1
fi
install -m 0755 "$found_bin" "$bin_dir/whisper"

echo "▶ Downloading model: $MODEL_FILE"
dest_model="$model_dir/$MODEL_FILE"
if [[ ! -f "$dest_model" ]]; then
  if ! curl -fL "$MODEL_URL" -o "$dest_model"; then
    flux_log_error "Failed to download model from $MODEL_URL"
    exit 1
  fi
else
  echo "↺ model exists — skipping download"
fi

# Write/update .env.local entries
echo "▶ Updating .env.local"
touch .env.local
upd() {
  local key="$1" val="$2"
  if grep -q "^${key}=" .env.local; then
    sed -i "s#^${key}=.*#${key}=${val}#" .env.local
  else
    echo "${key}=${val}" >> .env.local
  fi
}
upd WHISPER_BIN "$(pwd)/${bin_dir}/whisper"
upd WHISPER_MODEL_PATH "$(pwd)/${dest_model}"
upd VOICE_SAMPLE_RATE "16000"
upd VOICE_CHANNELS "1"

echo "✅ Whisper Mini ready:\n  WHISPER_BIN=$(pwd)/${bin_dir}/whisper\n  WHISPER_MODEL_PATH=$(pwd)/${dest_model}"
echo "   You can adjust model/binary paths in .env.local"

if [[ -x ./fluxibri ]]; then
  echo "▶ Voice status"
  # shellcheck disable=SC1090
  flux_load_dotenv .env.local
  ./fluxibri voice status || true
fi

