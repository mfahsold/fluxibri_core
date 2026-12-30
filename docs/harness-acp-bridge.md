---
title: Editor (ACP) and MCP bridges
description: Run a local model behind Powergate from an ACP editor, or read Fluxibri power, queue, and shared 3D status from an MCP client.
updated: 2026-12-30
search:
  boost: 1.4
---

<div class="fx-page-hero" markdown>
<div class="fx-eyebrow">Contracts</div>

# Editor (ACP) and MCP bridges

Run a local model behind Powergate from an ACP editor. Read Fluxibri power, queue, and shared 3D status from an MCP client.

</div>

Both bridges keep Powergate as the sole admission authority and
`fluxibri-sessiond` as the owner of workspace state. For the client
implementation order and refusal-code table, see the
[implementation & integration guide](integration-guide.md).

## Read Fluxibri status from an MCP client

Use the native executable bundled with the Mac app, or build it with
`make native-client` on macOS or Linux. Start `fluxibri-sessiond` with
`fluxibri service start`, then configure your MCP client to launch
`fluxibri mcp` over stdio. Clients started outside your shell may need the
absolute path to `fluxibri`. Pass `--socket PATH` to select another local
session socket.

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

Exposed read-only tools:

- `fluxibri_status` — live power readings plus text, vision, and voice verdicts.
- `fluxibri_queue` — waiting and finished task counts, scheduler state, and retry time.
- `fluxibri_desktop_status` — install state, config path, doctor result, and
  daemon/session readiness for the optional DeskDive bridge.
- `fluxibri_3d_status` — phase and `fluxibri://3d/TASK_ID/{model,preview,source}`
  resource URIs for one explicitly shared 3D task. Sharing is re-checked on
  every `resources/read`, and you can share or revoke a task via AppKit or
  `fluxibri 3d share|unshare TASK_ID`.

Status and queue tools take empty arguments. Results omit conversation
contents, task prompts, host paths, and persona details. The server supports
the `2026-07-28` stdio discovery flow and the `2025-11-25`, `2025-06-18`, and
`2024-11-05` initialization flows
([MCP stdio specification](https://modelcontextprotocol.io/specification/2026-07-28/basic/transports/stdio)).

### Google Antigravity (`agy` CLI & Python SDK)

1. **Expose live power & queue status to `agy` and `/swarm` via MCP:** Start
   `fluxibri-sessiond` (`fluxibri service start`) with `fluxibri` on `PATH`.
   Then add the portable stdio entry below to workspace `.agents/mcp_config.json`
   (project scope) or `~/.gemini/config/mcp_config.json` (global scope):

```json
{
  "mcpServers": {
    "fluxibri": {
      "command": "fluxibri",
      "args": ["mcp"]
    }
  }
}
```

   Verify the connection inside `agy` with `/mcp`. Both interactive `agy`
   sessions and `/swarm` workers can then read `fluxibri_status` and
   `fluxibri_queue` without waking cold workers or embedding host-specific user
   paths.

2. **Run 100%-local solar-gated agents via the Antigravity Python SDK:** Point
   `LocalOpenAIAgentConfig` at Powergate's loopback OpenAI endpoint using a
   logical alias (`"fleet"` or a `>=16K` `"code"` pool alias). Call
   `.lightweight()` to keep base prompt overhead compact for local context
   windows:

```python
import asyncio
from google.antigravity import Agent, LocalOpenAIAgentConfig

async def main() -> None:
    config = LocalOpenAIAgentConfig(
        base_url="http://127.0.0.1:8091/v1",
        model="fleet",
    ).lightweight()
    async with Agent(config) as agent:
        response = await agent.chat("Check the policy tests for edge cases.")
        async for token in response:
            print(token, end="", flush=True)
        print()

asyncio.run(main())
```

   Powergate remains the sole admission and routing authority. It selects an
   eligible local worker under live energy policy, enforces token caps, and
   fails closed with HTTP `503` + `Retry-After` when admission is closed.
   Never point `base_url` directly at a worker port.

## Local model in an ACP editor (DeepAI Code)

Powergate speaks OpenAI HTTP, while editors such as DeepAI Code launch local
agents through the `acpRegistry` driver over the
[Agent Client Protocol](https://agentclientprotocol.com):

```text
ACP editor ──ACP over stdio──► bridges/acp/bridge.py ──HTTP──► Powergate (:8091) ──► local worker
            (prompt, fs,                             (decide, cap,
             terminal,                                proxy or 503)
             permission)
```

### What the bridge does

- Implements ACP v1: `initialize`, `session/new`, `session/prompt`,
  `session/cancel`, allowing one active prompt per session. A session or
  request-ID cancellation discards the cancelled turn from running context
  while an in-flight worker completion may still finish before settling
  ([ACP cancellation](https://agentclientprotocol.com/protocol/v1/cancellation)).
- Runs a client-executed tool loop (`read_file`, `write_file`, `list_dir`,
  `run_command`) over `fs/read_text_file`, `fs/write_text_file`, and
  `terminal/create`, asking client permission before writing or executing.
- Streams replies incrementally over Server-Sent Events (`stream: true`,
  `Accept: text/event-stream, application/json`) as `agent_message_chunk`
  notifications with bounded parsing (`256 KiB` per line, `4 MiB` per response).
  It accepts non-SSE JSON replies if upstream returns JSON, fails explicitly on
  truncated streams without `[DONE]`, and reports tool steps via `tool_call`
  and `tool_call_update`.
- Turns Powergate `503` and `429` refusals into readable answers (reason, surplus in watts, and `Retry-After` delay, falling back to JSON `retry_after_s`) instead of protocol errors. Low solar surplus or full worker slots never look like a broken provider.

### Requirements and self-test

- Python 3.9+ standard library only (no virtualenv or external packages).
- A running Powergate endpoint (default `http://127.0.0.1:8091/v1` on the
  workstation). Never point the bridge directly at a local model worker. Set
  `FLUXIBRI_ACP_BASE_URL` (or `POWERGATE_BASE_URL`) explicitly on
  non-workstation hosts because the bridge does not discover hosts or workers.

Validate configuration and admission before registering in an editor:

```bash
python3 bridges/acp/bridge.py --check      # endpoint, alias, budgets; exit 2 on typo
python3 bridges/acp/bridge.py --self-test  # sends one prompt through Powergate
```

### Registering the provider

In DeepAI Code (**Settings → Providers → Add provider → ACP Registry → local
command**), point `commandPath` at `bridges/acp/bridge.py` (or `fluxibri acp`
when installed). Stdout stays strictly JSON-RPC while diagnostics write to
stderr. If the repository moves, re-run `bash install.sh` (or
`python3 scripts/setup.py --install-gate`) and update `commandPath`.

Because ACP does not advertise models, set `customModels` in
`~/.deepai-code/userdata/settings.json` (`providerInstances`) using a logical
Fluxibri alias such as `"auto"` or `"agent"` (retaining any existing keys):

```json
"fluxibri": {
  "driver": "acpRegistry",
  "displayName": "Fluxibri (solar-gated)",
  "enabled": true,
  "config": {
    "source": "local",
    "commandPath": "/absolute/path/to/bridges/acp/bridge.py",
    "customModels": ["auto"]
  }
}
```

## Configuration

Configure via editor process environment variables (or matching CLI flags).
Legacy `BONSAI_*` names remain accepted as a silent fallback when the
corresponding `FLUXIBRI_ACP_*` variable is unset:

| Variable | Default | Meaning |
|---|---|---|
| `FLUXIBRI_ACP_BASE_URL` (or `POWERGATE_BASE_URL`) | `http://127.0.0.1:8091/v1` | Powergate endpoint (never a worker URL) |
| `FLUXIBRI_ACP_MODEL` | `auto` | Logical model alias (`auto` applies `plan_turn` with `agent`/`fluxibri-small` + `X-Required-Tier`. Set `fleet` or a configured `channel:model` to override) |
| `POWERGATE_API_KEY` | `local` | Bearer token (only needed with `BYPASS_TOKEN`) |
| `FLUXIBRI_ACP_MAX_STEPS` | `12` | Maximum tool calls per prompt turn |
| `FLUXIBRI_ACP_MAX_TOKENS` | `512` | Token budget for one model reply |
| `FLUXIBRI_ACP_CONTEXT_CHARS` | `24000` | Character budget for retained conversation turns |
| `FLUXIBRI_ACP_RESET_ON_NEW_SESSION` | off | Clear backend state when a new ACP session opens |
| `FLUXIBRI_ACP_CONNECT_ATTEMPTS` | `3` | Connection retries on refused sockets (2 s apart) |
| `FLUXIBRI_ACP_TIMEOUT` | `900` | Seconds to wait for one model reply |

If the endpoint stays unreachable, the bridge replies with the reason and start
command instead of a bare connection error.

## When it fails

Run `make doctor DOCTOR_ARGS=--acp` to verify endpoint, config, and gate state
in one step.

| What you see | Likely cause | Check |
|---|---|---|
| `Model endpoint unavailable: ... not reachable` | Powergate is not listening on `:8091` | Run `make doctor`, or start the gate with `bash install.sh` or `python3 scripts/setup.py --install-gate` |
| Long wait with no output | Cold start on an `on_demand` worker or tool-call generation in flight | Check `/power` and the gate log, or lower `FLUXIBRI_ACP_MAX_TOKENS` |
| Provider lists no model | ACP does not publish a model picker | Add `"customModels": ["auto"]` to `settings.json` |

## Limits, stated plainly

- **Text only.** No image or audio input.
- **Bounded streaming and tool buffering.** Text deltas stream over SSE as tokens arrive (up to `256 KiB` per SSE line and `4 MiB` per response). Tool-call JSON fragments assemble before a tool step executes.
- **Bounded history.** Oldest complete turns drop above 24k characters while keeping active tool call/result pairs intact.
- **Four tools.** `read_file`, `write_file`, `list_dir`, and `run_command`.
- **One configured alias.** Sends `FLUXIBRI_ACP_MODEL`. Using `auto` (or pool aliases such as `agent` or `fleet`) still lets Powergate choose the eligible local worker.

## Status

Automated tests exercise ACP handshakes, tool loops, bounded steps,
cancellations, and gate refusals against stubs. Live editor and hardware
acceptance are deployment-specific ([operations.md](operations.md#acceptance-evidence)).
