---
title: Connect ACP editors and MCP clients
description: Run an editor's local model through Powergate with ACP, or read Fluxibri's power and queue status with an MCP client.
updated: 2026-12-14
search:
  boost: 1.4
---

<div class="fx-page-hero" markdown>
<div class="fx-eyebrow">Integration</div>

# Connect an ACP editor or MCP client

Run an editor's local model through Powergate with ACP, or read Fluxibri's power and queue status with an MCP client.

</div>

## Read Fluxibri status from an MCP client

MCP is available in the development checkout. Use the native executable
bundled with the development Mac app, or run
`make native-client` on macOS or Linux. Start the session service with
`fluxibri service start` on the Mac. Configure your MCP client to launch
`fluxibri mcp` over stdio. Clients that start commands outside your shell
may need the absolute path to the `fluxibri` executable. Use
`--socket PATH` to select a different local session service.

```json
{
  "mcpServers": {
    "fluxibri": {
      "command": "/absolute/path/to/fluxibri",
      "args": ["mcp"]
    }
  }
}
```

- `fluxibri_status` reads power readings and the current text, vision and Voice verdicts.
- `fluxibri_queue` reads waiting and finished task counts, scheduler state and retry time.
- `fluxibri_desktop_status` reads whether the optional DeskDive desktop bridge
  is installed, its config path, doctor result and daemon/session readiness.

The implementation order and refusal-code table for independent clients are
collected in the [implementation & integration guide](integration-guide.md).

- `fluxibri_3d_status` accepts one 3D task ID and returns phase and artifact links
  after the operator has explicitly shared the task. Use `resources/read` on an
  advertised `fluxibri://3d/TASK_ID/model`, `/preview` or `/source` URI.
  The service checks sharing for every read. To share or revoke access, use the
  task's AppKit action or `fluxibri 3d share TASK_ID` / `unshare`.

These tools are read-only. Status and queue summaries take empty arguments.
Results exclude conversation contents, task prompts, host paths and persona details.
The server
supports the 2026-07-28 stdio discovery flow and the 2025-11-25,
2025-06-18 and 2024-11-05 initialization flows.
[MCP stdio specification](https://modelcontextprotocol.io/specification/2026-07-28/basic/transports/stdio)

## Local model in DeepAI Code

The gate speaks OpenAI's API, but DeepAI Code picks models from its own
catalog: it has no field for a custom endpoint. What it does have is the
`acpRegistry` driver, which starts a local command and talks to it over the
[Agent Client Protocol](https://agentclientprotocol.com). That is the hook
this bridge uses.

```text
DeepAI Code ──ACP over stdio──► bridges/acp/bridge.py ──HTTP──► powergate ──► local model
              (prompt, fs,                      (decide, cap,
               terminal,                        proxy or 503)
               permission)
```

## What the bridge does

- Speaks ACP v1: `initialize`, `session/new`, `session/prompt`, `session/cancel`.
- Allows one active prompt per session. A session cancellation or a cancellation
  by JSON-RPC request ID affects only that prompt. A cancelled turn is discarded
  from the running context. An in-flight HTTP completion may still finish
  on the worker before cancellation settles. [ACP cancellation](https://agentclientprotocol.com/protocol/v1/cancellation)
- Runs a tool loop against the model: `read_file`, `write_file`, `list_dir`,
  `run_command`. Reads, writes and commands are executed by the **client**, not
  by the bridge: it calls `fs/read_text_file`, `fs/write_text_file`,
  `terminal/create` and friends, and asks for permission before writing or
  running anything.
- Streams the answer back as `agent_message_chunk` notifications, and reports
  each tool call as `tool_call` / `tool_call_update`.
- Turns the gate's `503` into a normal answer — the gate's own reason, the
  surplus in watts, and the retry delay — instead of a protocol error, so a dark
  afternoon does not look like a broken provider.

## Requirements

- Python 3.9 or newer, standard library only — no virtualenv, no packages.
- A running Powergate endpoint, by default `http://127.0.0.1:8091/v1` on
  the workstation. The bridge must not point directly at an MLX or llama.cpp
  worker: a refusal is turned into a readable answer precisely so the gate
  stays in the loop. For a different host, set `BONSAI_BASE_URL` to that
  host's Powergate endpoint.

On non-workstation hosts, configure the local Powergate URL explicitly; the
bridge does not discover hosts or workers.

## Check, then self-test, before registering

```bash
python3 bridges/acp/bridge.py --check      # endpoint, model, budgets; exit 2 on a typo
python3 bridges/acp/bridge.py --self-test  # one prompt through Powergate
```

`--check` needs no model and no network; it only validates the bridge's own
arguments and environment. `--self-test` sends one prompt and prints the
reply. If the second fails, the provider will fail too — fix the endpoint
first.

The installed workspace assumes the repository stays where it is; the
LaunchAgent holds absolute paths, and so does the provider's `commandPath`.
After moving the checkout, re-run `bash install.sh` (or `python3 scripts/setup.py --install-gate`) and update the provider path.

## Registering the provider

In DeepAI Code: **Settings → Providers → Add provider → ACP Registry**, then
choose the *local command* source and point it at the script:

```text
command: /absolute/path/to/fluxibri_core/bridges/acp/bridge.py
```

The bridge is executable from the checkout. The installed command also
supports `fluxibri acp` with the same options. The driver's settings are
`source`, `agentId`, `commandPath`, `commandArgs`, `authMethodId` and
`customModels`; a local agent needs nothing but the path. The app starts the
command with stdio pipes and speaks ACP to it, so the script must stay silent on
stdout — all logging goes to stderr, as above.

### If the provider lists no model

This bridge uses one configured alias. DeepAI Code populates the provider's
picker from the instance's `customModels` list. You can set it in the provider
configuration:

```json
"fluxibri": {
  "driver": "acpRegistry",
  "displayName": "Fluxibri (solar-gated)",
  "enabled": true,
  "config": {
    "source": "local",
    "commandPath": "/absolute/path/to/bridges/acp/bridge.py",
    "customModels": ["mlx-community/gemma-4-12B-it-4bit"]
  }
}
```

Put that object into `providerInstances` in the app's `settings.json` (under
`~/.deepai-code/userdata/`) and restart DeepAI Code. Keep whatever keys the
dialog already wrote and only add the missing ones.

## Configuration

The provider dialog passes no arguments, so configure through the environment
of the app process, or edit the defaults in the script.

| Variable | Default | Meaning |
|---|---|---|
| `BONSAI_BASE_URL` (or `POWERGATE_BASE_URL`) | `http://127.0.0.1:8091/v1` | Powergate endpoint; do not use a worker URL |
| `BONSAI_MODEL` | `mlx-community/gemma-4-12B-it-4bit` | Model alias sent upstream |
| `POWERGATE_API_KEY` | `local` | Bearer token, only needed with `BYPASS_TOKEN` |
| `BONSAI_MAX_STEPS` | `12` | Tool calls per prompt turn |
| `BONSAI_MAX_TOKENS` | `512` | Token budget for one model reply |
| `BONSAI_CONTEXT_CHARS` | `24000` | Character budget for the running conversation |
| `BONSAI_RESET_ON_NEW_SESSION` | off | Clear backend conversation state when a new ACP session opens |
| `BONSAI_CONNECT_ATTEMPTS` | `3` | Retries while the endpoint refuses connections (2 s apart) |
| `BONSAI_TIMEOUT` | `900` | Seconds to wait for one model reply |

If the endpoint stays down, the bridge answers with the reason and the
command that starts the local Powergate instead of a bare
"connection refused".

## When it fails

Three shapes, three checks. `make doctor DOCTOR_ARGS=--acp` covers all of
them in one command.

| What you see | What it is | Check |
|---|---|---|
| `Model endpoint unavailable: ... not reachable` | Powergate is not listening on :8091 | `make doctor`; start the local gate with `bash install.sh` (or `python3 scripts/setup.py --install-gate`) |
| No answer for minutes | the model is generating; 512 tokens at ~10 tok/s is already ~50 s | `/power`, server log; lower `BONSAI_MAX_TOKENS` |
| Provider lists no model | ACP does not advertise models | add `customModels`, see above |

A Powergate refusal reaches the editor as a readable reason and, when
available, a retry delay.

## Limits, stated plainly

- **Text only.** No image input, no audio.
- **No upstream streaming.** The bridge asks for a complete response and slices
  it into chunks; time-to-first-token is the model's full latency.
- **Bounded conversation history.** The bridge removes the oldest complete
  turns when they exceed the default 24k-character budget. It keeps the active
  turn intact and pairs retained tool results with their calls.
- **Four tools.** No glob, no grep, no patch — `run_command` covers those, at
  the price of a shell round trip.
- **One configured alias.** The bridge sends the alias from `BONSAI_MODEL`.
  Powergate still chooses the eligible route when the alias permits automatic
  routing.

## Status

Automated coverage exercises protocol handshakes, tool round trips, bounded
steps, refusals and endpoint configuration against stubs. Live provider and
hardware acceptance are deployment-specific; see
[operations.md](operations.md#acceptance-evidence). Register the provider in
the running application after configuring its Powergate endpoint.
