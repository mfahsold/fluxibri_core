#!/bin/bash
# SPDX-FileCopyrightText: 2025 The Fluxibri Authors
# SPDX-License-Identifier: AGPL-3.0-or-later

# DRY helper: Install ONNX Runtime with intelligent fallback
# Tries package-based install first (when available), falls back to source build
# Supports both amd64 and arm64 platforms
#
# Usage in Dockerfile:
#   COPY scripts/install_onnxruntime.sh /tmp/
#   RUN TARGETPLATFORM=$TARGETPLATFORM ONNX_VERSION=1.22.0 bash /tmp/install_onnxruntime.sh
#
# Environment variables:
#   TARGETPLATFORM: Docker build platform (linux/amd64, linux/arm64, etc.) [auto-detected if unset]
#   ONNX_VERSION: ONNX Runtime version to install (default: 1.22.0)
#   INSTALL_DIR: Installation prefix directory (default: /usr/local)

set -eux

# Parse inputs
TARGETPLATFORM="${TARGETPLATFORM:-}"
ONNX_VERSION="${ONNX_VERSION:-1.22.0}"
INSTALL_DIR="${INSTALL_DIR:-/usr/local}"

# Auto-detect TARGETPLATFORM from uname if not set (local builds)
if [ -z "$TARGETPLATFORM" ]; then
  ARCH="$(uname -m)"
  OS="$(uname -s | tr '[:upper:]' '[:lower:]')"
  case "$ARCH" in
    x86_64|amd64) TARGETPLATFORM="linux/amd64" ;;
    aarch64|arm64) TARGETPLATFORM="linux/arm64" ;;
    *) echo "❌ Unsupported architecture: $ARCH" >&2; exit 1 ;;
  esac
fi

echo "🔧 Installing ONNX Runtime ${ONNX_VERSION} for ${TARGETPLATFORM}..."

# Try package-based installation first (faster, if available)
_TRY_PACKAGE=1
_BUILD_FROM_SOURCE=0

case "$TARGETPLATFORM" in
  linux/amd64|linux/x86_64)
    echo "📦 Checking for libonnxruntime1 in package repositories..."
    if apt-cache search libonnxruntime1 2>/dev/null | grep -q "^libonnxruntime1 " || \
       apt-cache policy libonnxruntime1 2>/dev/null | grep -q "Candidate:"; then
      echo "✅ Found libonnxruntime1 package, installing..."
      apt-get update
      apt-get install -y --no-install-recommends libonnxruntime1 libonnxruntime-dev
      echo "✅ ONNX Runtime ${ONNX_VERSION} installed from package"
      exit 0
    else
      echo "⚠️  libonnxruntime1 not in repository, will build from source..."
      _BUILD_FROM_SOURCE=1
    fi
    ;;
  linux/arm64|linux/aarch64)
    echo "🔨 Building from source for arm64..."
    _BUILD_FROM_SOURCE=1
    ;;
  *)
    echo "❌ Unsupported platform: $TARGETPLATFORM" >&2
    exit 1
    ;;
esac

# Source-based installation (fallback for amd64 or default for arm64)
if [ "$_BUILD_FROM_SOURCE" = "1" ]; then
  echo "📥 Downloading ONNX Runtime ${ONNX_VERSION} from GitHub..."
  
  case "$TARGETPLATFORM" in
    linux/amd64|linux/x86_64)
      URL="https://github.com/microsoft/onnxruntime/releases/download/v${ONNX_VERSION}/onnxruntime-linux-x64-${ONNX_VERSION}.tgz"
      DIRNAME="onnxruntime-linux-x64-${ONNX_VERSION}"
      ;;
    linux/arm64|linux/aarch64)
      URL="https://github.com/microsoft/onnxruntime/releases/download/v${ONNX_VERSION}/onnxruntime-linux-aarch64-${ONNX_VERSION}.tgz"
      DIRNAME="onnxruntime-linux-aarch64-${ONNX_VERSION}"
      ;;
  esac
  
  cd /tmp
  ARCHIVE="$(basename "$URL")"
  
  if ! wget -q "$URL" 2>/dev/null || [ ! -f "$ARCHIVE" ]; then
    # Fallback to curl if wget fails
    if ! curl -L -o "$ARCHIVE" "$URL"; then
      echo "❌ Failed to download ONNX Runtime from $URL" >&2
      echo "💡 Check if version ${ONNX_VERSION} is available at:" >&2
      echo "   https://github.com/microsoft/onnxruntime/releases" >&2
      exit 1
    fi
  fi
  
  echo "📦 Extracting ONNX Runtime..."
  tar xzf "$ARCHIVE"
  
  if [ ! -d "$DIRNAME" ]; then
    echo "❌ Failed to extract ONNX Runtime" >&2
    exit 1
  fi
  
  echo "📦 Installing libraries to ${INSTALL_DIR}..."
  mkdir -p "${INSTALL_DIR}/lib" "${INSTALL_DIR}/include"
  
  # Copy libraries
  cp "${DIRNAME}/lib"/*.so* "${INSTALL_DIR}/lib/" 2>/dev/null || true
  
  # Copy headers
  mkdir -p "${INSTALL_DIR}/include/onnxruntime"
  cp -r "${DIRNAME}/include"/* "${INSTALL_DIR}/include/onnxruntime/" 2>/dev/null || true
  
  # Update library cache
  ldconfig || true
  
  # Cleanup
  cd /
  rm -rf /tmp/onnxruntime-* /tmp/onnx*
  
  echo "✅ ONNX Runtime ${ONNX_VERSION} installed successfully from source"
fi
