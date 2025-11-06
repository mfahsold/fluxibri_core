#!/bin/bash
#
# SPDX-FileCopyrightText: 2025 The Fluxibri Authors
#
# SPDX-License-Identifier: AGPL-3.0-or-later
#
# Runs golangci-lint on a specific set of packages.
# This script is a centralized solution to avoid typechecking errors when
# linting files across different directories.
#
# Usage: ./scripts/lint_specific_packages.sh

set -euo pipefail

# Default Go version, can be overridden by GO_VERSION env var
GO_VERSION=${GO_VERSION:-1.25}
LINT_TIMEOUT=${LINT_TIMEOUT:-5m}

# Packages to lint, derived from the failing command
PACKAGES=(
    "pkg/testutils/..."
    "pkg/orchestrator/..."
    "tests/..."
)

echo "🚀 Running golangci-lint on specific packages..."
echo "   - Go version: ${GO_VERSION}"
echo "   - Timeout: ${LINT_TIMEOUT}"
for pkg in "${PACKAGES[@]}"; do
    echo "   - Target: ./${pkg}"
done

# Run linter on each package sequentially to reduce memory consumption
for pkg in "${PACKAGES[@]}"; do
    echo "🔍 Linting ./${pkg}..."
    # The --timeout flag must be the first argument for golangci-lint
    golangci-lint run --timeout="${LINT_TIMEOUT}" "./${pkg}"
done

echo "✅ Linting complete."
