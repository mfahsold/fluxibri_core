#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2025 The Fluxibri Authors
#
# SPDX-License-Identifier: AGPL-3.0-or-later

# Wrapper maintained for backwards compatibility — delegates to unified GPU helper.
set -euo pipefail

exec "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/setup/setup_gpu_auto.sh" nvidia "$@"
