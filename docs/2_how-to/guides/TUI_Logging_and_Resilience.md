---
title: "TUI Logging & Resilience"
updated: 2026-01-09
---

# TUI Logging & Resilience

A hummingbird remembers every wingbeat. Our TUIs now keep transcripts
and stay responsive even when the wind turns.

# # What's Included

-   Persistent per‑run logs for Quick Up under
    `logs/quickup_YYYYMMDD-HHMMSS.log` and for Ops TUIs (Doctor,
    Self‑Check, Dev‑Stack, Dev‑Up, Logs) under
    `logs/op_<slug>_YYYYMMDD-HHMMSS.log`.
-   Automatic PTY→pipes fallback during Build when no output arrives
    (\~6 s); Ops TUIs also auto‑fallback after a short quiet window
    (\~3 s) to ensure visibility in constrained terminals.
-   A background LogHub tails compose/systemd logs continuously. The
    Logs view can be closed (`q`) without stopping the stream; a ring
    buffer shows recent lines when reopened. Filters (`o/r/w/a`) and `b`
    (bottom) improve navigation.
-   Time‑based partial flush (\~250 ms) and 4 KiB size‑flush for
    newline‑less outputs.
-   Clear abort semantics: `q/Esc` aborts cleanly; `Q` forces an
    immediate hard abort. Input passthrough (`i`) to respond to child
    prompts during PTY phases (e.g., installs).
-   Discoverability: current step header, log path, input mode, and
    scroll % are visible.

Takeaway: Users always see what's happening and can stop it safely.

# # Quick Up Transcript

-   Created automatically at start of Quick Up.
-   Contains: version tag, environment (role/controller/platforms), step
    banners, and raw console lines.
-   Visible under the viewport ("Log file: ...").

Why it matters: You can share a run's transcript for support or
regression tracking. No need to re‑run to reconstruct what happened.

# # Fallback Strategy

Some terminals interfere with PTYs (notably VS Code). To keep logs
flowing:

-   If the Build step receives no log lines via PTY for \~6 s, the TUI
    restarts that step using Stdout/Stderr pipes.
-   When `TERM_PROGRAM=vscode`, Build defaults to pipes from the start.
-   The UI prints a notice when falling back.

Env toggles:

-   The TUI now chooses sensible defaults automatically. Alt‑screen and
    mouse are enabled by default and auto‑disabled in VS Code terminals.
    PTY is preferred with automatic fallback to pipes when no output is
    detected. No runtime env toggles are required.
-   Optional: set `FLUXIBRI_TUI_DEBUG=1` to write a Bubble Tea log to
    `logs/` during development.

# # Partial Flush for Long Lines

Some tools update progress without newlines. We split on `\n` or `\r`,
but also:

-   Flush buffered text every \~250 ms while bytes arrive.
-   Flush at ≥ 4 KiB to avoid large, latent chunks.

This keeps build progress visible and prevents "silent" UI stalls.

# # Controls & Safety

-   Scroll: arrows, PgUp/PgDn, Home/End, mouse wheel.
-   Input passthrough to child PTY: `i` (ON/OFF in legend).
-   Abort: `q/Esc` clean quit; `Q` immediate hard abort.

# # Future Directions

-   Persist logs for all Ops TUIs (Doctor/Self‑Check/Dev‑Stack) with a
    ring buffer and optional tee to file.
-   Structured event markers in transcripts (JSON lines) for
    post‑processing.
-   Configurable flush intervals per tool (buildx, compose, custom).

Takeaway: Resilience features generalize across screens and enable
deeper diagnostics.
