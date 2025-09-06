---
title: "BitNet CLI"
summary: "Minimal CLI to exercise the BitNet streaming path"
updated: 2025-09-05
---
Humming wings beat a steady rhythm; tiny steps, true flight.

This CLI provides a lightweight way to smoke‑test the BitNet path end‑to‑end. It streams tokens to stdout and is compatible with the `BITNET_CLI` external‑backend mode in the worker service.

Takeaway: Use this CLI for quick streaming checks and to validate the orchestrator’s per‑job `prefer_backend` routing before native bindings land.

Usage
- Build:
  - Native stub (recommended): `go run -tags=bitnet ./cmd/bitnet_cli --model "$SMALL_MODEL_PATH" --prompt "hello"`
  - Fallback (no build tags): `go run ./cmd/bitnet_cli --model "$SMALL_MODEL_PATH" --prompt "hello"`
    - In fallback mode, the CLI still streams chunked echo output so external integration works on any machine.
- Read prompt from stdin: `BITNET_STDIN=1 go run -tags=bitnet ./cmd/bitnet_cli --model "$SMALL_MODEL_PATH" < prompt.txt`
- Control fallback chunking: `--chunk 16` and optional `--delay_ms 0`.

Integration with Worker
- External BitNet mode: set `BITNET_CLI` to the compiled CLI path and, optionally, `BITNET_STDIN=1`.
  - The worker’s BitNet service will execute `bitnet_cli --prompt <text>` or feed stdin when `BITNET_STDIN=1`.
- Orchestrator policy: when `ENERGY_MODE=eco`, jobs carry `prefer_backend=bitnet`. Workers honor this and try the BitNet path for that job (falling back to default when unavailable).

Build & Env
- Build the BitNet C stub library (optional when using fallback):
  - `scripts/setup_bitnet.sh` (generates `bitnet.pc`).
  - `cmd/loadenv` or `. env local_env/llama_env.sh` updates `PKG_CONFIG_PATH` to include BitNet and Llama PC paths.
- Compile CLI with native BitNet: `go run -tags=bitnet ./cmd/bitnet_cli ...`

What’s Available
- Minimal BitNet C stub: init/generate/close with streaming callback.
- Go `pkg/bitnet` cgo wrapper for the stub.
- CLI with stdin/flag prompt, compatible with worker external mode.
- Orchestrator `prefer_backend` policy: eco→bitnet, performance→llama.
- Devstack polish: unified fatal messages and a green boot progress bar.

What’s Planned (PRD alignment)
- Native bitnet.cpp binding with real model loading and parameters.
- Embedding support in BitNet (`Service.Embed`).
- Generation controls (temperature, top‑k/p, seed) via CLI flags and worker RPC.
- Backend auto‑selection based on live energy/latency signals, not just mode defaults.
- Benchmarks and energy profiling for the BitNet path.

Examples
- Quick local stream:
  - `go run -tags=bitnet ./cmd/bitnet_cli --model "$SMALL_MODEL_PATH" --prompt "Fluxibri hums."`
- Worker external mode:
  - `export BITNET_CLI=$(go env GOPATH)/bin/bitnet_cli` (or the compiled path)
  - `export ENERGY_MODE=eco`
  - `go run ./cmd/devstack` and send a prompt via the orchestrator client.

