# Fluxibri TUI Overhaul Implementation Plan

This plan extends the existing Bubble Tea architecture so the `fluxibri`
CLI delivers a full terminal cockpit: a grouped main menu, guided Quick
Up flow, reusable log viewers, a live monitor, filtered log review, and
an interactive settings editor. Each screen follows Bubble Tea's
Init/Update/View rhythm and reuses shared styles, shortcuts, and footer
legends.

# # Architecture Wiring

-   Keep Bubble Tea entry points under `cmd/fluxibri` with per-screen
    models plus shared helpers for sizing, styling, and PTY handling.
-   Wrap the Cobra `fluxibri up` command in a loop that runs the main
    menu program, dispatches to the selected screen, then returns to the
    menu unless the user exits.
-   Respect the `--non-interactive` flag by skipping Bubble Tea entirely
    and calling the same headless helpers used by the TUI flows.
-   Enable alt-screen and mouse scrolling by default, with the existing
    VS Code heuristic to fall back to plain mode.

``` go
func runUpCommand(cmd *cobra.Command, args []string) error {
    if opts.NonInteractive {
        return runStartStackHeadless()
    }

    for {
        choice, err := runMainMenuTUI()
        if err != nil || choice == menuExit {
            return err
        }

        if err := dispatchMenuChoice(choice); err != nil {
            return err
        }
    }
}
```

# # Main Menu Navigation

-   Use `bubbles/list` to render a full-screen picker with grouped
    sections (Start, Operations, Monitoring, Logs, Settings).
-   Provide arrow navigation plus numeric and mnemonic shortcuts mapped
    to each item. Implement `handleShortcut` to translate pressed keys
    into list selections.
-   Display a footer legend with `up/down: navigate`, `enter: select`,
    `/: filter`, `q: quit`.
-   Expose the chosen action as an enum stored on the model so the outer
    loop can dispatch.

# # Reusable Ops Model

-   Implement a shared `opModel` that runs a command, streams output,
    and exposes lifecycle state (pending, running, succeeded, failed).
-   Default to PTY execution; fall back to stdout/stderr pipes after a
    watchdog timeout or when the VS Code heuristic triggers.
-   Write all output lines into a viewport and to a per-run log file
    under `logs/`.
-   Allow toggling passthrough mode (`i`) to send keys to the child
    process when prompts appear.
-   Honor `q`/`ctrl+c` to terminate the child and exit the screen
    gracefully.

``` go
type opModel struct {
    title   string
    cmd     *exec.Cmd
    reader  *bufio.Reader
    viewport viewport.Model
    spinner spinner.Model
    state   opState
    logFile *os.File
}
```

# # Quick Up Flow

-   Sequence the four setup stages: Doctor, Check & Install, Build &
    Start Stack, Self-Check.
-   Maintain a slice of steps with status values (Pending, Running,
    Done, Error) and the active index.
-   Kick off the first command inside `Init`. Each start helper returns
    a `childStartedMsg` consumed in `Update` to mutate state safely.
-   Append log lines to a viewport and keep auto-scroll at the bottom
    when the user has not scrolled upward.
-   After each command exits, update the status, advance to the next
    step, and surface a completion summary. Abort the flow on the first
    failure.
-   Offer an abort confirmation when `q` or `ctrl+c` is pressed mid-run
    to avoid accidental termination.
-   Persist transcripts to `logs/quickup_YYYYMMDD-HHMMSS.log` and print
    the path beneath the viewport.

# # Standalone Operations

-   Doctor, Self-Check, Dev Stack, and similar single-command screens
    wrap the shared `opModel` with appropriate titles and commands.
-   After completion, leave the viewport visible so users can review
    logs; pressing `q` returns to the menu.
-   Mirror the Quick Up spinner and footer so all operations feel
    consistent.

# # Monitor Screen

-   Build a `monitorModel` with a spinner, last-refresh timestamp, and
    per-service status blocks for Redis, Retriever, Orchestrator, and
    future services.
-   Schedule periodic ticks (default 3s plus jitter) that call
    lightweight health probes and update cached results.
-   Render a compact dashboard showing each service with either `OK` or
    the most recent error message, plus the timestamp of the last update
    and a spinner in the header.
-   Only accept `q/esc` to exit; no other input is required.
-   Follow-up (TUI-11): extend the monitor with CPU/RAM/disk gauges, GPU
    telemetry, and an `R`-key refresh in a low-overhead collector.

# # Logs Viewer

-   Aggregate persisted log files from `logs/` for Orchestrator,
    Retriever, Web, and combined views.
-   Use a viewport for scrolling; support arrow keys, page keys,
    home/end, and mouse wheel.
-   Provide single-key filters (`o`, `r`, `w`, `a`) to switch sources,
    updating the viewport content immediately.
-   Refresh content periodically to pick up new log lines while the
    viewer is open.
-   Include a footer legend listing the filters and quit key.
-   Follow-up (TUI-12): layer log-level filters, ad-hoc search, and
    buffer growth controls without regressing streaming responsiveness.

# # Settings Editor

-   Present configuration fields as a vertical form using
    `bubbles/textinput` for free-form values and custom widgets for
    enumerations and toggles.
-   Navigation: Tab/Shift+Tab or Up/Down to move, Left/Right to cycle
    enumerations, Space to toggle booleans, Enter to confirm the current
    field.
-   Validate input in real time (required values, numeric ranges, port
    availability) and surface hints beneath the focused field.
-   Persist changes to `.env` and `.env.local` via existing helpers,
    then show a confirmation message with any follow-up actions (for
    example, rebuild reminders).
-   Allow users to cancel with `esc` without writing changes.

# # Shared UX Patterns

-   Consolidate layout helpers to render `header`, `content`, and
    `legend` consistently across models.
-   Use a single theme definition for headers, status icons (Pending,
    Running, Done, Error), and dimmed legends.
-   Ensure window resize messages recalculate viewport heights with
    reserved rows for headers and legends to avoid double footers.

# # Resilience & Testing

-   Cover PTY fallback, process termination, and log streaming through
    integration tests or scripted smoke tests in CI.
-   Exercise Quick Up success and failure paths, ensuring abort
    confirmations kill child processes cleanly.
-   Verify non-interactive flag bypasses Bubble Tea and that terminals
    without TTY (e.g., redirected output) degrade to plain mode.
-   Add unit tests for helpers such as shortcut mapping, log
    aggregation, and config validation routines.
-   Document manual validation steps (Quick Up happy path, VS Code
    terminal fallback, menu shortcuts) in the release checklist.

# # Rollout Notes

-   Update `fluxibri up --help` documentation to reference the new menu
    structure and shortcuts.
-   Record user-facing changes in the changelog and notify ops teams
    about the new logs viewer and monitor capabilities.
-   Coordinate with docs maintainers to refresh screenshots or animated
    casts illustrating the overhauled flow.
