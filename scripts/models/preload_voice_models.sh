#!/usr/bin/env bash
set -euo pipefail

# Fluxibri Voice Models Preloader (skeleton)
#
# Creates a shared model cache and prints next actions. Optionally downloads
# a small default set when URLs are provided via env vars.
#
# Env:
#   FLUX_MODEL_DIR   Base directory for shared models (default: /mnt/fluxibri-models)
#   WHISPER_MODEL    Optional URL or name (e.g. base.en, small) to fetch
#   PIPER_VOICE_URL  Optional direct URL to a Piper .onnx voice model
#   PIPER_CFG_URL    Optional direct URL to a Piper .onnx.json config
#   ARGOS_PKGS       Optional space-separated list of Argos pkg IDs (e.g. translate-de_en)

FLUX_MODEL_DIR="${FLUX_MODEL_DIR:-/mnt/fluxibri-models}"

echo "[preload] Using model dir: ${FLUX_MODEL_DIR}"
mkdir -p "${FLUX_MODEL_DIR}/whisper" "${FLUX_MODEL_DIR}/piper/voices" "${FLUX_MODEL_DIR}/argos"

manifest() {
  local key="$1" val="$2"
  printf '%s: %s\n' "$key" "$val" >>"${FLUX_MODEL_DIR}/manifest.txt"
}

echo "[preload] Preparing directories…"
manifest date "$(date -Iseconds)"

# Whisper (hint: use upstream scripts or pre-converted GGML/GGUF)
if [[ -n "${WHISPER_MODEL:-}" ]]; then
  echo "[preload] Whisper requested: ${WHISPER_MODEL}"
  case "${WHISPER_MODEL}" in
    tiny|base|small|medium|large|tiny.en|base.en|small.en)
      echo "[preload] Note: fetching official models requires git/cmake or a known GGML/GGUF mirror. Skipping auto-download in skeleton." ;;
    http*)
      echo "[preload] Downloading from URL…"
      curl -fsSL "${WHISPER_MODEL}" -o "${FLUX_MODEL_DIR}/whisper/model.bin" ;;
  esac
fi

# Piper voice
if [[ -n "${PIPER_VOICE_URL:-}" && -n "${PIPER_CFG_URL:-}" ]]; then
  echo "[preload] Downloading Piper voice…"
  curl -fsSL "${PIPER_VOICE_URL}" -o "${FLUX_MODEL_DIR}/piper/voices/voice.onnx"
  curl -fsSL "${PIPER_CFG_URL}"   -o "${FLUX_MODEL_DIR}/piper/voices/voice.onnx.json"
fi

# Argos packages (requires argospm if present)
if [[ -n "${ARGOS_PKGS:-}" ]]; then
  if command -v argospm >/dev/null 2>&1; then
    echo "[preload] Installing Argos packages: ${ARGOS_PKGS}"
    (cd "${FLUX_MODEL_DIR}/argos" && for p in ${ARGOS_PKGS}; do argospm install "$p" || true; done)
  else
    echo "[preload] argospm not found; skipping Argos installs."
  fi
fi

echo "[preload] Done. Manifest at ${FLUX_MODEL_DIR}/manifest.txt"
echo "[preload] Next: mount ${FLUX_MODEL_DIR} read-only into voice/orchestrator pods."

