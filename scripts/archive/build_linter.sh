#!/bin/bash
set -e

# Find the correct Go 1.25 executable, ignoring other versions
GO_EXECUTABLE=$(find /usr/local /snap /opt -path "*/go1.25*/bin/go" -type f -executable 2>/dev/null | head -n 1)

if [ -z "$GO_EXECUTABLE" ]; then
  # Fallback to the user's PATH if not found in common locations
  GO_EXECUTABLE=$(which go)
  if ! $GO_EXECUTABLE version | grep -q "go1.25"; then
    echo "❌ ERROR: Could not find the Go 1.25 executable. The script found $($GO_EXECUTABLE version)."
    echo "Please ensure 'go1.25' is in your PATH."
    exit 1
  fi
fi

echo "✅ Found Go 1.25 executable at: $GO_EXECUTABLE"
echo "   - Version: $($GO_EXECUTABLE version)"

echo "INFO: Removing old golangci-lint binary to ensure a clean build..."
rm -f "$(go env GOPATH)/bin/golangci-lint"

echo "INFO: Cleaning up temporary build directory..."
rm -rf /tmp/golangci-lint

echo "INFO: Cloning latest golangci-lint from source..."
git clone --depth 1 https://github.com/golangci/golangci-lint.git /tmp/golangci-lint

cd /tmp/golangci-lint

echo "INFO: Building golangci-lint with the correct Go version..."
# Use the specific Go executable to build
CGO_ENABLED=0 "$GO_EXECUTABLE" build -o golangci-lint ./cmd/golangci-lint

echo "INFO: Installing the newly built binary..."
mv ./golangci-lint "$(go env GOPATH)/bin/"

cd "/home/matthias/fluxibri_core"

echo "INFO: Cleaning up build repository..."
rm -rf /tmp/golangci-lint

echo "🎉 Successfully built and installed the latest golangci-lint using Go 1.25."
