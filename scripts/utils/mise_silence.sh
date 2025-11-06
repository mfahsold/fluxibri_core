#!/usr/bin/env bash
# Compatibility shim – source shared helpers and silence mise warnings
set -euo pipefail

# shellcheck disable=SC1091
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/lib/common.sh"

flux_silence_mise
