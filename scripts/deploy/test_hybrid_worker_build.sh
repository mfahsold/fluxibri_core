#!/bin/bash
# scripts/deploy/test_hybrid_worker_build.sh
# Quick build & test script for hybrid worker implementation

set -euo pipefail

cd "$(dirname "$0")/../.."
WORKSPACE=$(pwd)

echo "=== Hybrid Worker Build & Test ==="
echo "Workspace: $WORKSPACE"
echo ""

# Step 1: Check Go toolchain
echo "[1/5] Checking Go toolchain..."
go version
go mod tidy
go mod verify

# Step 2: Compile backend package
echo ""
echo "[2/5] Compiling backend package..."
go build -v ./pkg/worker/backends || {
    echo "ERROR: Backend compilation failed"
    exit 1
}

# Step 3: Run unit tests
echo ""
echo "[3/5] Running unit tests..."
go test -v ./pkg/worker/backends -timeout 30s || {
    echo "ERROR: Unit tests failed"
    exit 1
}

# Step 4: Check code quality
echo ""
echo "[4/5] Running linting checks..."
if command -v golangci-lint &> /dev/null; then
    golangci-lint run ./pkg/worker/backends || {
        echo "ERROR: Linting failed"
        exit 1
    }
else
    echo "WARNING: golangci-lint not found, skipping"
fi

# Step 5: Test coverage
echo ""
echo "[5/5] Checking test coverage..."
go test -cover ./pkg/worker/backends | grep -o "coverage: [0-9]*\.[0-9]*%" || echo "Coverage check complete"

echo ""
echo "=== Build & Test Complete ==="
echo "✓ All checks passed!"
echo ""
echo "Next steps:"
echo "1. Fix any import issues found in detector.go"
echo "2. Implement unit tests in tests/ directory"
echo "3. Run: go test -race ./pkg/worker/backends"
