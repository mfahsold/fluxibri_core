# Local Pi fixtures

This directory holds hermetic fixtures for the native workstation Pi stack.

## Files

- `minimal-import-extension.ts` — Minimal `@earendil-works/pi-coding-agent` import used by the supply-chain extension smoke. It writes a marker file to `FLUXIBRI_TEST_PI_SMOKE_MARKER_DIR` and is invoked through the published `bin/pi` with `--no-extensions -e <file> --print`.

## Runtime harness (Task 11)

The runtime acceptance suite (`tests/ops/local-pi-runtime-fixture.sh`) fakes the full loopback router and Pi JSON/JSONL path without network or model:

- **Router** — Fake `curl` serves `http://127.0.0.1:8080/health` (`status: ok`), `GET /props` (`role: router`, `max_instances: 1`, `models_autoload: false`), `GET /models?reload=1` and polling `GET /models` for single-model transitions, `POST /models/unload` and `POST /models/load` for `Qwen3.8-27B-UD-Q4_K_M`, and `GET /props?model=Qwen3.8-27B-UD-Q4_K_M&autoload=false` with exact `model_path` and `n_ctx == 16384`.
- **Model identity** — Fake Pi `PI_OFFLINE=1 pi --list-models` resolves `llama.cpp/Qwen3.8-27B-UD-Q4_K_M` from the tracked `integrations/pi/models.json`.
- **Cold start** — Fake `systemctl --user stop/start` and `ss` prove exclusive `127.0.0.1:8080` listener, then measure cold-load time and RSS via fake `/proc` and `ps`.
- **Chat and tools** — A temporary git repo with a unique marker exercises every built-in tool (`read`, `write`, `edit`, `bash`, `grep`, `find`, `ls`) through Pi JSON/JSONL output. Tool round-trip, `no_tool_response`, `session_resume`, `session_tree`, `manual_compaction`, and `auto_compaction` (12K-input/1K-output probe plus 20-turn run) are verified against JSON, not terminal colors.
- **Memory** — Fake `free` and `vmstat` enforce at least `1536 MiB` `MemAvailable`, at most `512 MiB` additional Swap, and after warmup `<1 MiB/s` Swap I/O. No `Exit 137`, no `NaN`/`Parser` marker. Phase A accepts only `stable` 16K; `extended` stays `enabled: false`.
- **XDG isolation** — All state lives under isolated `HOME`/`XDG_*` roots; no real `systemctl` or network is touched. Reports are written atomically under `${XDG_STATE_HOME}/fluxibri/pi/reports/<timestamp>.json`.

The fixture follows the existing `local-pi-*` harness conventions: controlled `PATH`, command logging via `FLUXIBRI_TEST_COMMAND_LOG`, and read-only `local-pi-check` validation.
