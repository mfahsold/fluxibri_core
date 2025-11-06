#!/bin/bash
#
# SPDX-FileCopyrightText: 2025 The Fluxibri Authors
#
# SPDX-License-Identifier: AGPL-3.0-or-later
#
# This script provides a robust method for building and installing golangci-lint
# from source, ensuring it is compiled with the project's required Go version.
# This is critical for avoiding toolchain compatibility issues.

set -euo pipefail

# --- Environment Sanity Check ---
echo "INFO: Starting environment sanity check..."

# Find the Go 1.25 installation directory.
# Searches common locations first, then falls back to 'which go'.
GO_1_25_PATH=""
# Adjusted search paths for standard Linux distributions
SEARCH_PATHS=("/usr/local/go" "/usr/lib/go" "/snap/go/current" "$HOME/sdk/go")
for path in "${SEARCH_PATHS[@]}"; do
    if [ -d "$path/bin" ] && [ -f "$path/bin/go" ] && "$path/bin/go" version | grep -q "go1.25"; then
        GO_1_25_PATH="$path/bin"
        break
    fi
done

# If not found in specific paths, check the system PATH as a fallback
if [ -z "$GO_1_25_PATH" ]; then
    if command -v go &> /dev/null && go version | grep -q "go1.25"; then
        GO_1_25_PATH=$(dirname "$(which go)")
    fi
fi

if [ -z "$GO_1_25_PATH" ]; then
    echo "❌ ERROR: Could not locate the Go 1.25 installation."
    echo "   Please ensure Go 1.25 is installed and its bin directory is accessible."
    exit 1
fi

echo "✅ Found Go 1.25 in: $GO_1_25_PATH"

# --- Build Execution ---
echo "INFO: Preparing to build golangci-lint..."

# Temporarily prepend the correct Go binary's directory to the PATH for this script's execution.
# This ensures that any 'go' command invoked from here resolves to the correct version.
export PATH="$GO_1_25_PATH:$PATH"

echo "   - PATH for this script session: $PATH"
echo "   - Go version to be used for build: $(go version)"

GOPATH=$(go env GOPATH)
LINT_BINARY_PATH="$GOPATH/bin/golangci-lint"

echo "INFO: Removing old golangci-lint binary (if it exists) at $LINT_BINARY_PATH..."
rm -f "$LINT_BINARY_PATH"

TEMP_BUILD_DIR="/tmp/golangci-lint"
echo "INFO: Cleaning up temporary build directory: $TEMP_BUILD_DIR..."
rm -rf "$TEMP_BUILD_DIR"

echo "INFO: Cloning the latest golangci-lint from source..."
git clone --depth 1 https://github.com/golangci/golangci-lint.git "$TEMP_BUILD_DIR"

cd "$TEMP_BUILD_DIR"

echo "INFO: Building golangci-lint from source..."
# This 'go' command will now resolve to the Go 1.25 binary due to the PATH modification.
# CGO_ENABLED=0 avoids potential C-related linking issues for a cleaner build.
CGO_ENABLED=0 go build -o golangci-lint ./cmd/golangci-lint

echo "INFO: Installing the newly built binary to $GOPATH/bin/..."
mv ./golangci-lint "$LINT_BINARY_PATH"

# Return to the original directory
cd "/home/matthias/fluxibri_core"

echo "INFO: Cleaning up build repository..."
rm -rf "$TEMP_BUILD_DIR"

echo "🎉 Successfully built and installed the latest golangci-lint using $(go version)."
echo "   - Installed at: $LINT_BINARY_PATH"
