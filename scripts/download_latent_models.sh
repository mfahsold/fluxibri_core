#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2025 The Fluxibri Authors
#
# SPDX-License-Identifier: AGPL-3.0-or-later

set -euo pipefail

MODEL_REPO=${LATENT_MODEL_REPO:-deepmind/language-perceiver}
TARGET_DIR=${1:-models/latent/perceiver}

usage() {
	cat <<'EOF'
Usage: scripts/download_latent_models.sh [target_dir]

Downloads the latent reasoning checkpoint (Perceiver IO by default) into the
repository's models directory. Override LATENT_MODEL_REPO to pull a different
model and optionally pass a destination directory.

Environment:
  LATENT_MODEL_REPO      Hugging Face repository to download (default: deepmind/language-perceiver)
  LATENT_MODEL_INCLUDE   Optional glob(s) to include (comma-separated)
  LATENT_MODEL_EXCLUDE   Optional glob(s) to exclude (comma-separated)
  HF_TOKEN               Hugging Face token; required for gated models

Example:
  LATENT_MODEL_REPO=deepmind/language-perceiver \
    scripts/download_latent_models.sh models/latent/perceiver
EOF
}

if [[ ${1:-} == "-h" || ${1:-} == "--help" ]]; then
	usage
	exit 0
fi

if ! command -v hf >/dev/null 2>&1 && ! command -v huggingface-cli >/dev/null 2>&1; then
	echo "error: huggingface-cli (hf) is required" >&2
	echo "Run scripts/bootstrap/setup_hf_cli.sh to install the CLI" >&2
	exit 1
fi

mkdir -p "${TARGET_DIR}"

if command -v hf >/dev/null 2>&1; then
	cmd=(hf download "$MODEL_REPO" --local-dir "$TARGET_DIR")
	if [[ -n ${LATENT_MODEL_INCLUDE:-} ]]; then
		cmd+=(--include "$LATENT_MODEL_INCLUDE")
	fi
	if [[ -n ${LATENT_MODEL_EXCLUDE:-} ]]; then
		cmd+=(--exclude "$LATENT_MODEL_EXCLUDE")
	fi
	if hf download --help 2>&1 | grep -q -- '--local-dir-use-symlinks'; then
		cmd+=(--local-dir-use-symlinks False)
	fi
	if [[ -n ${HF_TOKEN:-} ]]; then
		cmd+=(--token "$HF_TOKEN")
	fi
	"${cmd[@]}"
else
	cmd=(huggingface-cli download "$MODEL_REPO" --local-dir "$TARGET_DIR")
	if [[ -n ${LATENT_MODEL_INCLUDE:-} ]]; then
		cmd+=(--include "$LATENT_MODEL_INCLUDE")
	fi
	if [[ -n ${LATENT_MODEL_EXCLUDE:-} ]]; then
		cmd+=(--exclude "$LATENT_MODEL_EXCLUDE")
	fi
	"${cmd[@]}"
fi

echo "Latent model downloaded to ${TARGET_DIR}" >&2
