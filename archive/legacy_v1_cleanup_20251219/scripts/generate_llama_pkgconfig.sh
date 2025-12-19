#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2025 The Fluxibri Authors
# SPDX-License-Identifier: AGPL-3.0-or-later

# Generate llama.pc pkgconfig file based on actually built libraries
# This ensures we only link against libraries that exist (CPU-only vs GPU-enabled builds)

set -euo pipefail

# Configuration
PREFIX="${LLAMA_PREFIX:-/src}"
LIBDIR="${LLAMA_LIBDIR:-${PREFIX}/build}"
INCLUDEDIR="${LLAMA_INCLUDEDIR:-${PREFIX}/third_party/llama.cpp}"
OUTPUT="${LLAMA_PKGCONFIG_OUTPUT:-/usr/local/lib/pkgconfig/llama.pc}"

# Detect version from upstream llama.pc if available
VERSION="1.0"
if [ -n "${LLAMA_UPSTREAM_PC:-}" ] && [ -f "$LLAMA_UPSTREAM_PC" ]; then
    VERSION=$(grep '^Version:' "$LLAMA_UPSTREAM_PC" | head -n1 | cut -d' ' -f2- || echo "1.0")
fi

# Build Libs line dynamically based on which libraries exist
libs="-L\${libdir} -Wl,--start-group"

# Core libraries (always required)
for lib in llama ggml ggml-base ggml-cpu; do
    if [ -f "${LIBDIR}/lib${lib}.a" ]; then
        libs="$libs -l${lib}"
    else
        echo "ERROR: Required library lib${lib}.a not found in ${LIBDIR}" >&2
        exit 1
    fi
done

# Optional GPU libraries (only if built)
for lib in ggml-vulkan ggml-opencl; do
    if [ -f "${LIBDIR}/lib${lib}.a" ]; then
        libs="$libs -l${lib}"
        echo "INFO: Including GPU library lib${lib}.a" >&2
    else
        echo "INFO: Skipping GPU library lib${lib}.a (not built)" >&2
    fi
done

libs="$libs -Wl,--end-group"

# Add system libraries (always needed)
libs="$libs -lcurl -lgomp -lstdc++"

# Add GPU runtime libraries only if GPU libraries were built
if [ -f "${LIBDIR}/libggml-vulkan.a" ]; then
    libs="$libs -lvulkan"
fi
if [ -f "${LIBDIR}/libggml-opencl.a" ]; then
    libs="$libs -lOpenCL"
fi

# Standard system libraries
libs="$libs -lm -lpthread -ldl"

# Create output directory
mkdir -p "$(dirname "$OUTPUT")"

# Generate pkgconfig file
cat > "$OUTPUT" <<EOF
prefix=${PREFIX}
libdir=\${prefix}/build
includedir=\${prefix}/third_party/llama.cpp

Name: llama
Description: llama.cpp inference library
Version: ${VERSION}
Libs: ${libs}
Cflags: -I\${includedir} -I\${includedir}/common -I\${includedir}/ggml/include
EOF

echo "Generated pkgconfig: $OUTPUT" >&2
echo "Libraries: ${libs}" >&2

# Validate the generated pkgconfig
if command -v pkg-config >/dev/null 2>&1; then
    export PKG_CONFIG_PATH="$(dirname "$OUTPUT"):${PKG_CONFIG_PATH:-}"
    if pkg-config --exists llama; then
        echo "INFO: pkgconfig validation successful" >&2
        pkg-config --libs llama >&2
    else
        echo "WARNING: pkgconfig validation failed" >&2
    fi
fi
