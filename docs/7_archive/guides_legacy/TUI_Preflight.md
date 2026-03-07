---
title: "TUI Preflight"
updated: 2026-01-09
---

*A hummingbird smooths its feathers before the sprint.*

# TUI Preflight

The preflight helper trims the manual checklist down to one predictable
script. Run it before launching the `fluxibri` TUI so the menu can focus
on orchestrating runtime orchestration and diagnostics without
duplicating shell logic.

**Takeaway:** Use the preflight script to handle prerequisites and image
builds once, then defer workflows to the TUI.

# # Quick Setup

*A nimble hover lines up the runway.*

-   Run `scripts/checks/tui_preflight.sh` (or `make tui-preflight`) to
    verify that the CLI binary, llama libraries, `.env`, and
    `local_env/llama_env.sh` exist before launch. Provisioning and
    installs stay in Quickstart.
-   When `CTX_STORE=warp` is set, preflight seeds minimal context
    documents (if absent) and warms a Warp‑Core index
    (`go run ./cmd/context_builder` with `CTX_BUILD_WARP=1`) so the
    first TUI run starts with a ready index.
-   The preflight helper now auto-starts the local phi-mini stub
    (`cmd/phi_mini_embed_server`) when no `PHI_MINI_ENDPOINT` is
    configured and confirms readiness via `/healthz`. Set
    `PHI_MINI_ENDPOINT` or `PHI_MINI_STUB_DISABLE=1` to use a dedicated
    embedding service instead.
-   Prefer staying in Go land? `fluxibri up --preflight` performs the
    same verification before the menu appears; pair it with `--quick`
    for a one-command Quick Up or `--preflight-only` to stop after
    preparation.
-   The script logs to `logs/tui_preflight_<timestamp>.log`, teeing
    output to the terminal for quick review.

**Takeaway:** One command prepares binaries, packages, and verification
logs needed for a smooth TUI run.

# # Log Artifacts

*A soft trill leaves a breadcrumb in the canopy.*

-   Logs live under `logs/tui_preflight_*.log`; share the file when
    handing off to another developer so they can replay installation
    history.
-   Pair the log with the TUI's own `logs/op_*.log` files when debugging
    Quick Up or Dev Stack steps---the timestamps align for
    cross-referencing.
-   To change the storage location, run the script from a directory with
    your preferred `logs/` symlink.

**Takeaway:** Keep the run log alongside the TUI logs to trace installs
and follow-up actions effortlessly.

# # Pairing With The TUI

*A hummingbird loops back to guide the launch.*

-   After preflight completes, start the menu with `./fluxibri up` and
    choose the Quick Up, Dev Stack, or Self-Check entries instead of
    re-running shell helpers manually.
-   Rely on the TUI panels to download models, start services, and
    stream unit test output; Quick Up now brings the stack up via
    compose-only mode so builds stay in the preflight phase.
-   When an action fails, press `E` inside the panel to open the saved
    log file for that run, keeping investigation DRY.

**Takeaway:** Let the TUI drive installs, service startups, and
diagnostics once prerequisites are in place.
