#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2025 The Fluxibri Authors
#
# SPDX-License-Identifier: AGPL-3.0-or-later
#
# Thin wrapper for backward compatibility.
# Delegates to unified deployment module.
#
# Usage: ./scripts/deploy_service.sh SERVICE [COMPOSE_FILE]

set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
deploy_module="$script_dir/quickstart/deploy.sh"

# Delegate to unified module
exec "$deploy_module" service "$@"
