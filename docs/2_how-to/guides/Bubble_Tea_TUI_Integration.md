---
title: "Bubble Tea TUI Integration"
updated: 2026-01-09
---

# Bubble Tea TUI Integration

A hummingbird hovers; swift wings, clear rhythm. Our TUIs follow the
same beat: input → update → view.

# # Architecture

The CLI exposes a few interactive screens built with Bubble Tea:

-   Quick Up: Doctor → Check/Install → Build & Start (Docker) →
    Self‑Check (final health)
-   Ops screens: Doctor, Self‑Check, Dev Stack (bare-metal services)
-   Monitor: Redis/Retriever/Orchestrator health probe with three-second
    polling
-   Logs: Background LogHub viewer with filters (`o/r/w/a`, `b`)
-   Settings: Configuration editor for `.env` / `.env.local`
-   Picker: `fluxibri up` menu (Install, Start, Diagnose, Monitor, Logs,
    Settings, Exit) with grouped sections, numeric shortcuts, and an
    inline filter prompt (`/`)

Takeaway: Each screen is a Bubble Tea model that renders a `viewport`
with streaming logs and a compact footer legend.

# # Event Loop & Models

Tiny bird, tight loop. Bubble Tea drives messages through
`Init → Update → View`.

-   Init: start spinner and (optionally) the first command.
-   Update: handle keys, mouse, window size, log lines, and
    child‐process lifecycle.
-   View: compose header, viewport (with scrollbar), summary, and footer
    legend.

Key files and entry points:

-   `cmd/fluxibri/tui_up.go`: menu picker
-   `cmd/fluxibri/tui_quickup.go`: Quick Up flow
-   `cmd/fluxibri/tui_ops.go`: shared log/ops model for Doctor,
    Self‑Check, Dev‑Stack
-   `cmd/fluxibri/tui_shared.go`: key handling, viewport sizing, PTY
    helpers
-   `cmd/fluxibri/tui_theme.go`: styles, scrollbar, legends, version tag

Takeaway: The Update function owns all state transitions; Views stay
pure.

# # Script & CLI Integration

A hummingbird links air-currents; our TUIs bridge to CLI and scripts the
same way.

  ---------------------------------------------------------------------------------------------------------------------------------------------------------
  TUI screen / step CLI invoked                                                   Script touchpoints (wrappers)             Notes
  ----------------- ------------------------------------------------------------- ----------------------------------------- -------------------------------
  Quick Up --       `fluxibri doctor --fix -v`                                    `scripts/bootstrap/setup_llama_cpp.sh`,   Ensures llama.cpp archives,
  Doctor                                                                          `scripts/build/buildx.sh`,                Buildx builder, and local
                                                                                  `scripts/ops/start_redis_stack.sh`        registry/Redis when needed.

  Quick Up -- Check `fluxibri check --strict -v` → `fluxibri install --yes -v`    `scripts/checks/check_prereqs.sh`,        Validates prerequisites,
  & Install                                                                       `scripts/bootstrap/install_go_local.sh`   installs Go/tooling as
                                                                                                                            required.

  Quick Up -- Build `fluxibri install stack --mode docker --build --compose -v`   `scripts/build/build_everything.sh`,      Builds binaries/images, reuses
  & Start Stack                                                                   `scripts/ops/start_redis_stack.sh`        Buildx/registry, then launches
                                                                                                                            the compose stack.

  Quick Up --       `fluxibri self-check`                                         ---                                       Runs inline diagnostics; no
  Self-Check                                                                                                                external script needed.

  Dev Up            `fluxibri dev-up`                                             `scripts/build/build_everything.sh`,      Prebuilds binaries, starts
                                                                                  `scripts/ops/start_redis_stack.sh`        native services; mirrors Quick
                                                                                                                            Up build step.

  Doctor            `fluxibri doctor --fix -v`                                    Same as Quick Up -- Doctor                The TUI Doctor shortcut reuses
  (standalone)                                                                                                              the shared flow.

  Self-Check        `fluxibri self-check`                                         ---                                       Shares implementation with
  (standalone)                                                                                                              Quick Up step 4.

  Monitor           `fluxibri monitor` (internal Tea model)                       ---                                       Pure Go health probes for
                                                                                                                            Redis/Retriever/Orchestrator.

  Logs              `fluxibri logs` / `fluxibri logs --plain`                     ---                                       TUI by default; `--plain`
                                                                                                                            streams to stdout for
                                                                                                                            scripting.
  ---------------------------------------------------------------------------------------------------------------------------------------------------------

Takeaway: Each TUI action wraps a CLI command, and those commands now
route through the new `scripts/bootstrap/`, `scripts/build/`, and
`scripts/ops/` entry points for shared setup.

# # Layout & Viewport

Two wingbeats: body and legend. We give the viewport most space, then
append a single legend row.

-   `renderViewportWithScrollbar(vp)`: joins content with a 1‑char
    vertical scrollbar
-   Reserved rows: header + blank lines + summaries + step list +
    legend. We keep a safety cushion to avoid footer duplication in
    terminals that reflow aggressively (e.g., VS Code). The TUI enables
    alt‑screen and mouse by default, and disables both automatically in
    VS Code terminals. No runtime toggles are necessary in typical use.

Takeaway: We explicitly compute reserved rows to prevent the footer
appearing twice during rapid redraws.

# # PTY & Streaming Logs

Heartbeat on a line. We attach child processes to a PTY so interactive
prompts still work.

-   Start: `pty.Start(cmd)` creates a pseudo‑terminal for the child.
-   Read: `readNext(*bufio.Reader)` returns one logical line at a time,
    splitting on `\n` or `\r` so buildx/compose progress lines remain
    readable. It also performs a time‑based partial flush (\~250 ms) and
    a size‑based flush (≥ 4 KiB) for long, newline‑less outputs.
-   Exit: we wait on `Cmd.Wait()` concurrently and surface a `procExit`
    message so headers show a red ✖ on failure.

Race‑free attach in Quick Up:

-   Old pattern: mutate model fields inside the tea.Cmd that starts the
    process → risk of racing with Update.
-   New pattern: send `childStartedMsg{cmd, reader, ptyF}` and set model
    state in Update only.

Benign PTY closures:

-   Some terminals report `read /dev/ptmx: file already closed` as the
    PTY ends. We treat EOF/EIO/closed as a clean end of stream.

Takeaway: Carry all child handles in messages; treat common PTY closure
errors as EOF.

# # Resilience: PTY→Pipes Fallback

When a terminal or child tool doesn't emit visible output through a PTY
(notably some VS Code terminals), Quick Up switches to plain pipes
automatically.

-   Watchdog: if no log arrives via PTY during Build for \~6 s, the TUI
    kills the child and restarts it using Stdout/Stderr pipes, keeping
    the UI responsive and logs flowing.
-   VS Code heuristic: `TERM_PROGRAM=vscode` defaults to pipes for the
    Build step.
-   Hinting: the UI prints a visible notice before and during fallback.

Takeaway: Users always get live logs, even when the PTY path misbehaves.

# # Persistent Logging

Quick Up writes a per-run transcript to
`logs/quickup_YYYYMMDD‑HHMMSS.log`.

-   Includes: version, role/controller/platforms, step banners, raw
    console lines.
-   Discoverability: the log path is shown under the viewport.
-   Control: no flags required; automatic creation per Quick Up run.
-   Dev Up/Bare-Metal runs tee each service through
    `startProcessLogged`, yielding files such as
    `logs/serv_orchestrator_YYYYMMDD-HHMMSS.log` for post-run triage.

Env toggles (for terminals/tools):

-   Optional: `FLUXIBRI_TUI_DEBUG=1` writes a Bubble Tea debug log to
    `logs/`.

Takeaway: Transcripts enable support and post-mortem debugging without
reruns.

# # Monitor Screen

Feather-light checks keep the flock alert. A dedicated monitor model
spins every three seconds to watch our core services.

-   Redis: `redis.NewClient` pings with the configured password and pool
    timeouts. Failures surface as inline error text.
-   Retriever: gRPC health probe (`healthpb.NewHealthClient`) ensures
    the worker registry endpoint reports `SERVING`.
-   Orchestrator: direct `LLMService.Ping` verifies control-plane
    reachability and shows the resolved address.
-   Legend: minimal footer (`q/Esc`) keeps the view focused; the header
    spinner indicates the last refresh.

Takeaway: One glance shows whether data, retrieval and orchestration are
still beating in rhythm.

# # Keys, Mouse, Input Modes

Hover, glide, then dive. Default mode scrolls; you can "dive" into the
child when needed.

-   Scroll: arrow keys, PgUp/PgDn, Home/End, mouse wheel.
-   Mouse capture: enabled automatically and disabled in VS Code
    terminals---no manual toggle required.
-   Toggle input passthrough: `i` (type into the child PTY for prompts).

Helpers: `handleTUIKey` and `handleSimpleScrollKeys` unify interactions
across screens.

Takeaway: Keep scroll as the default, rely on the automatic mouse
heuristics, and make input passthrough explicit and reversible.

# # Error Semantics & Status Mapping

Wings tilt; direction is clear. Errors map consistently to UI signals.

-   Log stream EOF/EIO/closed → stop reading; do not mark the step as
    failed.
-   Child exit (`procExit` or Quick Up's `childExitMsg`) → header ✖ and
    step `Error` when non‑zero.
-   Quick Up step transitions: pending → running → done/error;
    Self‑Check runs last.

Takeaway: Separate stream termination from process exit to avoid false
failures.

# # Known Hiccups & Fixes

Tiny turbulences; stable flight.

-   Duplicate footer: widen reserved rows; consider disabling alt‑screen
    in debug. See `tui_ops.go:WindowSizeMsg` and
    `quickup.reservedLines()`.
-   "child not running (spawn failed)": race in Quick Up attach ---
    fixed by passing handles via `childStartedMsg`.
-   "read /dev/ptmx: file already closed": benign PTY closure ---
    treated as EOF.
-   Self‑Check fails on `localhost:9000`: Orchestrator not running or
    not exposed --- start via Quick Up/Dev‑Stack or set
    `ORCHESTRATOR_ADDR`.

Takeaway: These issues are terminal/attach timing related; guard
attaches, widen layout margins, and improve messages.

# # Debugging Checklist

Hummingbird's eye; crisp and quick.

-   Enable TUI debug: `FLUXIBRI_TUI_DEBUG=1` No need to toggle
    alt‑screen; it's handled automatically.
-   Run steps outside TUI: `fluxibri doctor --fix -v`,
    `fluxibri check --strict -v`, `fluxibri self-check`
-   Docker Compose visibility:
    `docker compose -f deploy/compose/docker-compose.yml ps` and `logs`
-   Dev‑Stack headless:
    `fluxibri devstack --debug 2>&1 | tee devstack.log`

Takeaway: Reproduce outside the TUI to isolate environment vs. UI
issues.

# # Contributing Notes

We build together, light and fast. When proposing TUI changes:

-   Reference `AGENTS.md` in PRs and follow the repo's Change Logging
    policy.
-   Add concise entries under `[Unreleased]` in `CHANGELOG.md` for UX
    fixes.
-   Keep sections short; ensure a clear "Next steps" in user‑visible
    errors.

Takeaway: Small, readable diffs keep our hummingbird agile.
