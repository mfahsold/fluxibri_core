# Local model in DeepAI Code

The gate speaks OpenAI's API, but DeepAI Code picks models from its own
catalog: it has no field for a custom endpoint. What it does have is the
`acpRegistry` driver, which starts a local command and talks to it over the
[Agent Client Protocol](https://agentclientprotocol.com). That is the hook
this bridge uses.

```text
DeepAI Code ──ACP over stdio──► acp_bridge.py ──HTTP──► powergate ──► llama.cpp
              (prompt, fs,                      (decide, cap,
               terminal,                        proxy or 503)
               permission)
```

## What the bridge does

- Speaks ACP v1: `initialize`, `session/new`, `session/prompt`, `session/cancel`.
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
- A running endpoint, by default `http://127.0.0.1:8090/v1`:
  - **Workstation (macOS) without a gate:** the MLX server, `mlx_server.py`,
    permanently via a LaunchAgent — `make setup` installs it,
    [install.md](install.md) explains the details,
    [models.md](models.md#serve-it) the manual path. The bridge then speaks
    to the model directly: every editor prompt is answered, watts aside.
  - **Workstation with a gate:** the gate sits at `:8091` in front of the MLX
    server ([README](../README.md)), and `BONSAI_BASE_URL=http://127.0.0.1:8091/v1`
    puts the editor behind the same door as everything else. That is the
    configuration this repository recommends: the bridge turns a refusal
    into a readable answer precisely so the gate stays in the loop.
  - **Jetson:** the power gate in front of llama.cpp is `:8090` — see
    [operations.md](operations.md).

With the default port the bridge works on any host without arguments; the
gate is one environment variable, not a code path.

## Check, then self-test, before registering

```bash
cd scripts/local-llm/bonsai
python3 acp_bridge.py --check        # endpoint, model, budgets; exit 2 on a typo
python3 acp_bridge.py --self-test    # one prompt through the gate
```

`--check` needs no model and no network; it only validates the bridge's own
arguments and environment. `--self-test` sends one prompt and prints the
reply. If the second fails, the provider will fail too — fix the endpoint
first.

The installed workspace assumes the repository stays where it is; the
LaunchAgent holds absolute paths, and so does the provider's `commandPath`.
After moving the checkout, run `make setup` and update the provider path.

## Registering the provider

In DeepAI Code: **Settings → Providers → Add provider → ACP Registry**, then
choose the *local command* source and point it at the script:

```text
command: /absolute/path/to/fluxibri_core/scripts/local-llm/bonsai/acp_bridge.py
```

Make it executable first (`chmod +x acp_bridge.py`). The driver's settings are
`source`, `agentId`, `commandPath`, `commandArgs`, `authMethodId` and
`customModels`; a local agent needs nothing but the path. The app starts the
command with stdio pipes and speaks ACP to it, so the script must stay silent on
stdout — all logging goes to stderr, as above.

### If the provider lists no model

ACP has no way to advertise models, so the picker is fed from the instance's
`customModels` list. The dialog hides that field; adding it by hand fills the
picker:

```json
"fluxibri-bonsai": {
  "driver": "acpRegistry",
  "displayName": "Fluxibri (Bonsai, solar-gated)",
  "enabled": true,
  "config": {
    "source": "local",
    "commandPath": "/absolute/path/to/scripts/local-llm/bonsai/acp_bridge.py",
    "customModels": ["bonsai-27b"]
  }
}
```

Put that object into `providerInstances` in the app's `settings.json` (under
`~/.deepai-code/userdata/`) and restart DeepAI Code. Keep whatever keys the
dialog already wrote and only add the missing ones.

The asm micro tier registers the same way as a second instance
(`acpRegistry_local_acp_asm`), with `--base-url http://127.0.0.1:8099/v1`,
`--model asm-qwen3-0.6b`, `--context-chars 2000`, `--max-steps 1`,
`--max-tokens 256` and `--reset-on-new-session` in `commandArgs`; see
[models.md](models.md#micro-tier-optional) for what that tier can and cannot
do. It needs the relay up (`scripts/local-llm/asm/start.sh`) before the first
prompt. One engine means one conversation: `--reset-on-new-session` clears
the relay's KV cache when the editor opens a session, and `--max-steps 1`
keeps a 0.6B model out of the tool loop.

## Configuration

The provider dialog passes no arguments, so configure through the environment
of the app process, or edit the defaults in the script.

| Variable | Default | Meaning |
|---|---|---|
| `BONSAI_BASE_URL` (or `POWERGATE_BASE_URL`) | `http://127.0.0.1:8090/v1` | Endpoint |
| `BONSAI_MODEL` | `bonsai-27b` | Model alias sent upstream |
| `POWERGATE_API_KEY` | `local` | Bearer token, only needed with `BYPASS_TOKEN` |
| `BONSAI_MAX_STEPS` | `12` | Tool calls per prompt turn |
| `BONSAI_MAX_TOKENS` | `512` | Token budget for one model reply |
| `BONSAI_CONTEXT_CHARS` | `24000` | Character budget for the running conversation; lower it for prefill-bound backends (the asm micro tier registers with 2000) |
| `BONSAI_RESET_ON_NEW_SESSION` | off | Clear the backend conversation when a new ACP session opens; needed when one engine serves every session (the asm micro tier) |
| `BONSAI_CONNECT_ATTEMPTS` | `3` | Retries while the endpoint refuses connections (2 s apart) |
| `BONSAI_TIMEOUT` | `900` | Seconds to wait for one model reply |

If the endpoint stays down, the bridge answers with the reason and the
command that starts it — on this workstation
`launchctl kickstart -k gui/$(id -u)/com.fluxibri.bonsai-serve`, in the
foreground `make serve` — instead of a bare "connection refused".

## When it fails

Three shapes, three checks. `make doctor DOCTOR_ARGS=--acp` covers all of
them in one command.

| What you see | What it is | Check |
|---|---|---|
| `Model endpoint unavailable: ... not reachable` | nothing listens on :8090 | `make doctor`; start the server with `make serve` or the LaunchAgent |
| No answer for minutes | the model is generating; 512 tokens at ~10 tok/s is already ~50 s | `/power`, server log; lower `BONSAI_MAX_TOKENS` |
| Provider lists no model | ACP does not advertise models | add `customModels`, see above |

A refusal with a reason (`No surplus power for the local model: ...`) is not a
failure. It is the gate doing its job, forwarded to the editor as text.

## Limits, stated plainly

- **Text only.** No image input, no audio.
- **No upstream streaming.** The bridge asks for a complete response and slices
  it into chunks; time-to-first-token is the model's full latency.
- **Short memory.** The running context is trimmed to roughly 24k characters to
  keep a 27B model responsive; long sessions forget early turns.
- **Four tools.** No glob, no grep, no patch — `run_command` covers those, at
  the price of a shell round trip.
- **One model.** `customModels` and model switching are ignored; the alias comes
  from `BONSAI_MODEL`.

## Status

Tested here: the protocol (`python3 -m unittest test_acp_bridge`), the tool
round trips, the step limit, and the 503 path — against a stub model and a stub
client. End to end against the real pack: bridge → gate (surplus 580 W) → MLX
server → `ok` in 28 s, `make doctor DOCTOR_ARGS=--acp`. Registering the provider is a step only you
can take in the running application; the fields exist in the driver, but the
dialog belongs to the app.
