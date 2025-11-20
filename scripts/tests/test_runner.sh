#!/usr/bin/env bash
# Run tests for a specific category

set -euo pipefail

CATEGORY=${1:-unit}
CGO=${CGO_ENABLED:-0}
COUNT=${COUNT:-1}
TIMEOUT=${TIMEOUT:-10m}
PACKAGES=${2:-./...}

# Check if we should use changed packages only
if [[ "$PACKAGES" == "changed" ]]; then
  PACKAGES=$(scripts/checks/go_changed_packages.sh)
fi

echo "Running tests with category: $CATEGORY (CGO=$CGO)"
echo "Packages: $PACKAGES"

export TEST_CATEGORY=$CATEGORY
go test -tags $CATEGORY -timeout $TIMEOUT -count $COUNT $PACKAGES