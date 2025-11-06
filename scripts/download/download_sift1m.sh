#!/usr/bin/env bash
# Copyright 2025 Fluxibri Contributors
# SPDX-License-Identifier: Apache-2.0

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
DATA_DIR="${DATA_DIR:-$PROJECT_ROOT/testdata/sift}"

echo "=== SIFT1M Dataset Downloader ==="
echo "Data directory: $DATA_DIR"

# Create directory
mkdir -p "$DATA_DIR"
cd "$DATA_DIR"

# Download if not present
ARCHIVE="sift.tar.gz"
URL="ftp://ftp.irisa.fr/local/texmex/corpus/$ARCHIVE"

if [[ -f "sift_base.fvecs" ]]; then
    echo "✓ SIFT1M already downloaded"
    echo "Files:"
    ls -lh sift_*.fvecs sift_*.ivecs 2>/dev/null || true
    exit 0
fi

echo "Downloading SIFT1M from $URL..."
if command -v wget &>/dev/null; then
    wget -c "$URL" -O "$ARCHIVE"
elif command -v curl &>/dev/null; then
    curl -L -o "$ARCHIVE" "$URL"
else
    echo "Error: wget or curl required for download"
    exit 1
fi

echo "Extracting..."
tar -xzvf "$ARCHIVE" --strip-components=1

echo "Cleaning up archive..."
rm -f "$ARCHIVE"

echo ""
echo "✓ SIFT1M downloaded successfully!"
echo ""
echo "Files:"
ls -lh sift_*.fvecs sift_*.ivecs

echo ""
echo "Dataset info:"
echo "  - Base: 1M × 128D vectors (~512 MB)"
echo "  - Query: 10k × 128D vectors (~5 MB)"
echo "  - Ground Truth: 10k × 100 neighbors (~4 MB)"
echo ""
echo "Usage:"
echo "  export SIFT1M_PATH=$DATA_DIR"
echo "  go test ./pkg/warpstore/testdata -v"
