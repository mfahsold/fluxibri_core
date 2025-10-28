# TUI Manual Test Plan

*A nimble hummingbird verifies each wingbeat.*

# # 1) Logs --- Background streaming, filters, jump to bottom

-   Start: `./fluxibri up` → "Logs".
-   Expect: "Service Logs (streaming --- q to return)" and the legend
    shows `o/r/w/a` filter, `b` to bottom.
-   Actions:
    - Press `b` → viewport jumps to bottom.
    - Press `o` (orchestrator) → only orchestrator lines remain
        visible; `a` returns to all.
    - Press `q` → returns to main menu; re-enter "Logs" → stream is
        still running.
-   Persisted file: `logs/stream_logs_YYYYMMDD-HHMMSS.log` grows
    continuously.

# # 2) Self‑Check --- Summary footer + RediSearch detection

-   Run: `./fluxibri self-check`.
-   Expect:
    - Per-step lines for Redis, Retriever, Orchestrator.
    - Summary footer:
        - Redis/Retriever/Orchestrator endpoints and OK/FAIL.
        - "Time-to-first-log" marker.
    - If running bare‑metal redis-server without RediSearch, expect a
        warning: "RediSearch module not loaded".

# # 3) Quick Up Wizard --- Role selection and controller validation

-   Start: `./fluxibri up` → "Install (Quick Up)".
-   Steps:
    - Role: use ↑/↓ (or `S`/`C`/`W`) to highlight the node type, then
        press Enter.
    - Workers: enter controller as `host:port` → invalid format shows
        an inline error; valid input proceeds.
    - Optional build platforms, then Enter to confirm.
-   Run proceeds with the standard Quick Up flow.
-   Reference: see **Script & CLI Integration** in
    `Bubble_Tea_TUI_Integration.md` for the exact CLI commands and
    scripts triggered per step.

# # 4) Dev Up --- Per-service logs (retriever/orchestrator/worker)

-   Run: `./fluxibri dev-up`.
-   Expect:
    - Binaries are prebuilt into `build/` (first run); subsequent runs
        reuse them.
    - Per-service logs are teed to files:
        - `logs/serv_retriever_YYYYMMDD-HHMMSS.log`
        - `logs/serv_orchestrator_YYYYMMDD-HHMMSS.log`
        - `logs/serv_worker_small_YYYYMMDD-HHMMSS.log`
    - On startup failure, inspect these files for the first error
        line.

# # 5) Honey Badger --- Power budget negotiation and metric

-   Precondition: start Orchestrator (via Dev Up or Dev Stack).
-   Set budget: `./fluxibri energy budget --set 120`
-   Expect: orchestrator logs show "\[honeybadger\] power budget set to
    120.000".
-   Metrics: open `http://localhost:PORT/metrics` (see logs for port) →
    contains `power_budget 120`.

Takeaway: The TUI now keeps logs streaming in the background, summarises
self-check results, validates worker/controller inputs, tees service
logs for diagnosis, and exposes a simple power budget path for Honey
Badger.

# # 6) Monitor --- Redis/Retriever/Orchestrator pulse check

-   Run: `./fluxibri up` → "Monitor".
-   Expect: header spinner, three rows (Redis, Retriever, Orchestrator)
    and a footer legend showing `q/Esc` only.
-   Behaviour:
    - Within the first refresh, Redis shows ✔ when
        `redis.NewClient().Ping` succeeds; incorrect passwords bubble up
        inline.
    - Retriever row displays the resolved address from
        `resolveRetrieverAddrInteractive()` and transitions to ✔ when
        gRPC health returns `SERVING`.
    - Orchestrator row shows ✔ once `LLMService.Ping` succeeds;
        failures keep the spinner and print the gRPC error message.
-   Quit with `q` -\> returns to the main menu immediately.

Takeaway: Operators can confirm the control plane is alive without
tailing logs.
