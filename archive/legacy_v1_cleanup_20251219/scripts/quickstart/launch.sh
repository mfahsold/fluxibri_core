#!/usr/bin/env bash
# Quickstart launch phase: start the Fluxibri TUI on demand.
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$script_dir/common.sh"

phase_id="launch"
phase_label="Launch TUI"
qs_phase_start "$phase_id" "$phase_label"

repo_root="$(qs_repo_root)"
cd "$repo_root"

if [[ ! -x ./fluxibri ]]; then
  flux_die "fluxibri binary missing. Run quickstart build phase with CLI enabled first."
fi

if ! ./fluxibri down; then
  flux_log_warn "fluxibri down reported issues; continuing"
fi

./fluxibri up "$@"

qs_phase_complete "$phase_id" "$phase_label"
