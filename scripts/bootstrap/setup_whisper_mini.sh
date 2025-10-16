#!/usr/bin/env bash
# setup_whisper_mini.sh — Fetch a small Whisper.cpp bundle and model for local STT
#
# This helper downloads a prebuilt whisper binary (from ggerganov/whisper.cpp
# releases) and a compact GGML model (from Hugging Face), writes reasonable
# defaults into .env.local and prints a short readiness summary.
#
# Defaults target a fast CPU‑only setup:
#  - binary:  prebuilt whisper CLI when available; otherwise build from source
#  - model:   ggml-small.en-q5_1.bin (fallback to ggml-base.en.bin if unavailable)
#  - audio:   16 kHz mono
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$script_dir/../lib/common.sh"
cd "$(flux_repo_root)"

WHISPER_VER=${WHISPER_VER:-v1.6.2}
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

hf_token="${HUGGINGFACE_TOKEN:-${HF_TOKEN:-}}"
curl_args=("-fSL")
if [[ -n "$hf_token" ]]; then
  curl_args+=("-H" "Authorization: Bearer $hf_token")
fi

echo "▶ Acquiring whisper binary ($asset_arch)"
have_bin=0
# Try prebuilt release asset first
url="https://github.com/ggerganov/whisper.cpp/releases/download/${WHISPER_VER}/whisper-${WHISPER_VER}-${asset_arch}.tar.gz"
tarball="$tmpdir/whisper.tar.gz"
if curl "${curl_args[@]}" "$url" -o "$tarball"; then
  tar -xzf "$tarball" -C "$tmpdir"
  found_bin=$(find "$tmpdir" -type f -name whisper -perm -u+x | head -n1 || true)
  if [[ -n "$found_bin" ]]; then
    install -m 0755 "$found_bin" "$bin_dir/whisper"
    have_bin=1
  else
    flux_log_warn "whisper binary not found in release archive; will build from source"
  fi
else
  flux_log_warn "No prebuilt whisper asset at $url; will build from source"
fi

if (( have_bin == 0 )); then
  echo "▶ Building whisper.cpp from source"
  srcdir="$tmpdir/whisper.cpp"
  git clone --depth 1 https://github.com/ggerganov/whisper.cpp "$srcdir" >/dev/null 2>&1 || git clone https://github.com/ggerganov/whisper.cpp "$srcdir"
  # Prefer faster build; rely on make default which builds CLI as 'main'
  # Ensure CMAKE_BUILD_PARALLEL_LEVEL is unset or has a valid value
  if [[ -z "${CMAKE_BUILD_PARALLEL_LEVEL:-}" ]] || ! [[ "${CMAKE_BUILD_PARALLEL_LEVEL}" =~ ^[0-9]+$ ]] || [[ "$CMAKE_BUILD_PARALLEL_LEVEL" -le 0 ]]; then
    export CMAKE_BUILD_PARALLEL_LEVEL=$(nproc || echo 2)
  fi
  make -C "$srcdir" -j"$(nproc || echo 2)"
  for candidate in \
    "$srcdir/build/bin/whisper-cli" \
    "$srcdir/build/bin/main" \
    "$srcdir/main"; do
    if [[ -x "$candidate" ]]; then
      install -m 0755 "$candidate" "$bin_dir/whisper"
      have_bin=1
      break
    fi
  done
fi

if (( have_bin == 0 )); then
  flux_log_error "Failed to acquire a whisper binary (prebuilt and source build both failed)"
  exit 1
fi

echo "▶ Downloading model: $MODEL_FILE"
dest_model="$model_dir/$MODEL_FILE"
if [[ ! -f "$dest_model" ]]; then
  if ! curl "${curl_args[@]}" "$MODEL_URL" -o "$dest_model"; then
    flux_log_warn "Model not found at $MODEL_URL — falling back to ggml-base.en.bin"
    MODEL_FILE_FALLBACK="ggml-base.en.bin"
    MODEL_URL_FALLBACK="https://huggingface.co/ggerganov/whisper.cpp/resolve/main/${MODEL_FILE_FALLBACK}"
    dest_model="$model_dir/$MODEL_FILE_FALLBACK"
    if ! curl "${curl_args[@]}" "$MODEL_URL_FALLBACK" -o "$dest_model"; then
      flux_log_error "Failed to download fallback model from $MODEL_URL_FALLBACK"
      exit 1
    fi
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
