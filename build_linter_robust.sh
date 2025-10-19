#!/bin/bash
set -e

# --- Environment Sanity Check ---
echo "INFO: Starting environment sanity check..."

# Find the Go 1.25 installation directory.
# Searches common locations first, then falls back to 'which go'.
GO_1_25_PATH=""
SEARCH_PATHS=("/usr/local/go" "/usr/lib/go" "/snap/go" "$HOME/sdk")
for path in "${SEARCH_PATHS[@]}"; do
    if [ -f "$path/bin/go" ] && "$path/bin/go" version | grep -q "go1.25"; then
        GO_1_25_PATH="$path/bin"
        break
    fi
done

# If not found in specific paths, check the system PATH
if [ -z "$GO_1_25_PATH" ]; then
    if go version | grep -q "go1.25"; then
        GO_1_25_PATH=$(dirname "$(which go)")
    fi
fi

if [ -z "$GO_1_25_PATH" ]; then
    echo "❌ ERROR: Could not locate the Go 1.25 installation."
    echo "   Please ensure Go 1.25 is installed and accessible."
    exit 1
fi

echo "✅ Found Go 1.25 in: $GO_1_25_PATH"

# --- Build Execution ---
echo "INFO: Preparing to build golangci-lint..."

# Temporarily prepend the correct Go binary to the PATH for this script's execution
export PATH="$GO_1_25_PATH:$PATH"

echo "   - PATH for this script: $PATH"
echo "   - Go version to be used: $(go version)"

echo "INFO: Removing old golangci-lint binary..."
rm -f "$(go env GOPATH)/bin/golangci-lint"

echo "INFO: Cleaning up temporary build directory..."
rm -rf /tmp/golangci-lint

echo "INFO: Cloning latest golangci-lint from source..."
git clone --depth 1 https://github.com/golangci/golangci-lint.git /tmp/golangci-lint

cd /tmp/golangci-lint

echo "INFO: Building golangci-lint from source..."
# This 'go' command will now resolve to the Go 1.25 binary
CGO_ENABLED=0 go build -o golangci-lint ./cmd/golangci-lint

echo "INFO: Installing the newly built binary..."
mv ./golangci-lint "$(go env GOPATH)/bin/"

cd "/home/matthias/fluxibri_core"

echo "INFO: Cleaning up build repository..."
rm -rf /tmp/golangci-lint

echo "🎉 Successfully built and installed the latest golangci-lint using $(go version)."
