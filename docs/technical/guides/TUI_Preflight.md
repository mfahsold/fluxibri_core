---
title: TUI Preflight
summary: Minimal manual prep before launching the Fluxibri TUI.
updated: 2025-09-17
---

_A hummingbird smooths its feathers before the sprint._

# TUI Preflight

The preflight helper trims the manual checklist down to one predictable script. Run it before launching the `fluxibri` TUI so the menu can focus on orchestrating installs, builds, and diagnostics without duplicating shell logic.

**Takeaway:** Use the preflight script to handle prerequisites once, then defer workflows to the TUI.

## Quick Setup

_A nimble hover lines up the runway._

- Run `scripts/checks/tui_preflight.sh` (or `make tui-preflight`) to build the CLI, install system packages with `fluxibri install --yes`, and re-check the environment via `fluxibri check --strict -v`.
- Pass `--skip-build` when you only need to refresh packages, or `--skip-check` if you plan to validate inside the TUI’s Self-Check panel.
- The script logs to `logs/tui_preflight_<timestamp>.log`, teeing output to the terminal for quick review.

**Takeaway:** One command prepares binaries, packages, and verification logs needed for a smooth TUI run.

## Log Artifacts

_A soft trill leaves a breadcrumb in the canopy._

- Logs live under `logs/tui_preflight_*.log`; share the file when handing off to another developer so they can replay installation history.
- Pair the log with the TUI’s own `logs/op_*.log` files when debugging Quick Up or Dev Stack steps—the timestamps align for cross-referencing.
- To change the storage location, run the script from a directory with your preferred `logs/` symlink.

**Takeaway:** Keep the run log alongside the TUI logs to trace installs and follow-up actions effortlessly.

## Pairing With The TUI

_A hummingbird loops back to guide the launch._

- After preflight completes, start the menu with `./fluxibri up` and choose the Quick Up, Dev Stack, or Self-Check entries instead of re-running shell helpers manually.
- Rely on the TUI panels to download models, build images, and stream unit test output; they reuse the same Go codepaths that power the CLI subcommands.
- When an action fails, press `E` inside the panel to open the saved log file for that run, keeping investigation DRY.

**Takeaway:** Let the TUI drive installs, builds, and diagnostics once prerequisites are in place.
