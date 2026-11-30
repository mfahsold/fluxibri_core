# Architecture

Three processes and one signal. On a workstation the gate is optional and
the model server is the endpoint itself; on the Jetson the gate is the only
thing allowed to talk to the model.

```text
             ┌────────────────────────────┐
  plant ────►│ exporter: JSON snapshot    │  pv_w, load_w, battery_soc,
  (PV,       │ (Shelly, HA, Modbus, ...)  │  battery_charge_w, price
   battery)  └─────────────┬──────────────┘
                          │ HTTP GET, cached for ENERGY_TTL
                          ▼
             ┌────────────────────────────┐
 harness ───►│ powergate :8090            │  /v1/chat/completions
 (Pi, any    │ decide() → allow or 503    │  /v1/models (pass through)
  OpenAI     │ route: model → channel     │  /power, /healthz, /channels
  client,    │ class: X-Job-Class         │  /v1/session (voice grants)
  scheduler) │ grant: one voice slot      │
             └──────┬─────────┬───────┬───┘
                    │ text    │ vision│ grant only,
                    ▼         ▼       ▼ audio is direct
             ┌──────────┐ ┌────────┐ ┌──────────────┐
             │ model    │ │ vision │ │ voice server │  each: OpenAI API
             │ server(s)│ │ server │ │ (no proxying)│  or a local socket
             └──────────┘ └────────┘ └──────────────┘
```

On the workstation `scripts/local-llm/bonsai/mlx_server.py` replaces
`llama.cpp`, and the port changes: the model server owns :8090, so a gate in front of it
moves to another port (`POWERGATE_PORT`) with
`UPSTREAM_BASE=http://127.0.0.1:8090/v1`. One port, one owner — never both.

The harness layer is not part of this repository. The reference wiring is
Pi through its `models.json` (`deploy/pi/`) plus the thin scheduler
`scripts/agent_loop.py`, whose memory half (`scripts/memory.py`: facts, journal, recall) keeps what the context windows cannot; the contract at that seam is
[harness-contract.md](harness-contract.md).

## Why this shape

- **One gate, not a scheduler.** There is nothing to schedule: one host, a
  few channels, one household. The gate answers a single question per
  request — may this run now, and with how many tokens — plus one per
  voice session: may this conversation run, and for how many minutes.
- **The signal is data, not code.** Anything that can emit the JSON contract
  in [power-signals.md](power-signals.md) works: an inverter app, Home
  Assistant, a Shelly plug, a cron job with a forecast.
- **No cluster.** A balcony plant yields 0–800 W. The Jetson idles at ~7 W.
  K3s, a registry, and an orchestration layer would cost more than they save.
- **Fail closed.** Missing, stale, or unparsable signals refuse work. A silent
  "yes" is the only failure mode that costs money.

## Components

| Component | Responsibility | Code |
|---|---|---|
| Power gate | read signal, decide, route, grant sessions, proxy or refuse | `powergate/server.py` |
| Configuration | validate environment, policy and env file before binding | `powergate/config.py`, `server.py --check` |
| Policy | thresholds → tier, model, token cap; session grants for voice | `powergate/budget.py` |
| Model server | load and serve one model | llama.cpp on the Jetson and the Pi 5 (external), `scripts/local-llm/bonsai/mlx_server.py` on the workstation |
| Exporter | turn the plant into JSON | yours, see the contract |
| ACP bridge | offer the gate as a model in DeepAI Code | `scripts/local-llm/bonsai/acp_bridge.py`, see [harness-acp-bridge.md](harness-acp-bridge.md) |
| Pi provider template | let Pi (the reference harness) see the gate | `deploy/pi/models.json.example`, see [harness-contract.md](harness-contract.md) |
| Ambient scheduler | ask /power, run one-shot harness tasks in solar windows | `scripts/agent_loop.py`, see [harness-contract.md](harness-contract.md) |
| Doctor | read-only probe of the running chain | `scripts/doctor.py`, see [operations.md](operations.md#is-it-up) |

## Request path

1. A harness posts an OpenAI-style body to `/v1/chat/completions`, with
   `X-Job-Class` saying whether something is waiting on the answer. A body
   with an image part is metered as a vision forward pass (`MODEL_VISION`);
   a voice model name here is a 400 — voice starts with `POST /v1/session`.
   A model named in the channel table (its `models` list, or a bound
   `MODEL_*` alias) keeps its name through the verdict: naming is routing,
   the verdict is permission.
2. The gate reads its cached snapshot; if it is older than `ENERGY_TTL`, it
   refetches. If the fetch fails and the snapshot is older than
   `ENERGY_STALE_MAX`, the request is refused as `stale power signal`.
3. `decide()` returns a tier, the model name for that tier, and a token
   cap. Background class: only the batch threshold says yes — battery
   buffer and tariff cheapness are interactive allowances.
4. Refused: `503` with `Retry-After` (900 s for background) and the
   decision in the body. The queue belongs to the harness; this is its
   scheduling signal. Allowed: the body is rewritten (`model`, capped
   `max_tokens`) and proxied.
5. The response carries `X-Power-Tier`, `X-Power-Model`,
   `X-Power-Surplus-W`, `X-Power-Job-Class`. `/power[?class=]` adds the
   trend and, when rising, `next_window_s` — see
   [harness-contract.md](harness-contract.md).

## What this deliberately is not

- No multi-node scheduling, no queue, no fairness policy. The `503` and
  its `Retry-After` are the whole scheduling interface; the harness queues.
- No model download automation; `docs/models.md` says what to fetch.
- No authentication of its own. Bind it to loopback behind a reverse proxy.
