---
title: "TUI Logging & Resilience"
summary: "Persistent logs, PTY→pipes fallback, and responsive controls"
updated: 2025-09-11
---

# TUI Logging & Resilience

A hummingbird remembers every wingbeat. Our TUIs now keep transcripts and stay responsive even when the wind turns.

## What’s Included

- Persistent per‑run logs for Quick Up under `logs/quickup_YYYYMMDD-HHMMSS.log`.
- Automatic PTY→pipes fallback during Build when no output arrives (~6 s).
- Time‑based partial flush (~250 ms) and 4 KiB size‑flush for newline‑less outputs.
- Clear abort semantics: `q/Esc` then `y` (soft abort), `Q` for immediate hard abort.
- Discoverability: current step header, log path, input mode, and scroll % are visible.

Takeaway: Users always see what’s happening and can stop it safely.

## Quick Up Transcript

- Created automatically at start of Quick Up.
- Contains: version tag, environment (role/controller/platforms), step banners, and raw console lines.
- Visible under the viewport (“Log file: …”).

Why it matters: You can share a run’s transcript for support or regression tracking. No need to re‑run to reconstruct what happened.

## Fallback Strategy

Some terminals interfere with PTYs (notably VS Code). To keep logs flowing:

- If the Build step receives no log lines via PTY for ~6 s, the TUI restarts that step using Stdout/Stderr pipes.
- When `TERM_PROGRAM=vscode`, Build defaults to pipes from the start.
- The UI prints a notice when falling back.

Env toggles:

- `FLUXIBRI_TUI_BUILD_PTY=0` → force pipes (recommended for flaky terminals)
- `FLUXIBRI_TUI_NO_ALTSCREEN=1` → disable the alternate screen
- `FLUXIBRI_TUI_DEBUG=1` → enable Bubble Tea debug logging

## Partial Flush for Long Lines

Some tools update progress without newlines. We split on `\n` or `\r`, but also:

- Flush buffered text every ~250 ms while bytes arrive.
- Flush at ≥ 4 KiB to avoid large, latent chunks.

This keeps build progress visible and prevents “silent” UI stalls.

## Controls & Safety

- Scroll: arrows, PgUp/PgDn, Home/End, mouse wheel.
- Input passthrough to child PTY: `i` (ON/OFF in legend).
- Abort: `q/Esc` then `y` (soft); `Q` immediate hard abort.

## Future Directions

- Persist logs for all Ops TUIs (Doctor/Self‑Check/Dev‑Stack) with a ring buffer and optional tee to file.
- Structured event markers in transcripts (JSON lines) for post‑processing.
- Configurable flush intervals per tool (buildx, compose, custom).

Takeaway: Resilience features generalize across screens and enable deeper diagnostics.

