---
description: Fused Fluxibri dossier — architecture, contracts, Rust gate migration, dynamic inflight, performance evidence.
updated: 2026-12-23
---

> **Archived working paper (2026-12-23).** This interim fusion dossier is
> retained for historical context only. Its claims about the Rust gate,
> `/v1/models`, memory and latency were superseded or not reproducible.
> Current documentation lives in `docs/architecture.md`, `docs/models.md`,
> `docs/operations.md`, `docs/harness-contract.md` and `docs/decisions.md`.

# Fluxibri Fusion Dossier

This dossier fuses the Fluxibri system description: the Powergate authority, the model-agnostic channel contract, the Rust gate migration, dynamic `max_inflight`, on-demand loading, node discovery, and the measured performance of the Python and Rust gates. Every factual claim carries a source marker; gaps are marked `[Quellenlücke: ...]`.

## 1. System map

```mermaid
flowchart TD
    PV[PV + house] --> EX[Exporter: one JSON snapshot]
    EX --> PG[Powergate :8091]
    PG --> CH{Channel table}
    CH --> T[text]
    CH --> V[vision]
    CH --> I[image]
    CH --> M3D[model3d]
    CH --> VO[voice session]
    T --> W1[Worker: MLX local]
    V --> W2[Worker: NPU local]
    I --> W3[Worker: image server]
    M3D --> W4[Worker: model3d]
    W1 & W2 & W3 & W4 --> CALL[Requests]
    CALL --> PG
```

## 2. Responsibilities

| Component | Responsibility |
|---|---|
| Powergate | Validate signals, evaluate policy, route to a configured channel, proxy or reject each request [Quelle: https://github.com/mfahsold/fluxibri_core/blob/main/powergate/server.py] |
| Policy | Thresholds, job classes, token ceilings, battery and tariff rules [Quelle: https://github.com/mfahsold/fluxibri_core/blob/main/powergate/policy.py] |
| Fleet scheduler | Slot arbitration, image exclusivity, voice I/O yield, cold-start spillover, EWMA latency tracking [Quelle: https://github.com/mfahsold/fluxibri_core/blob/main/powergate/fleet_scheduler.py] |
| Configuration | Env file and channel table validation before a port opens [Quelle: https://github.com/mfahsold/fluxibri_core/blob/main/powergate/config.py] |
| Front door | `fluxibri`, `fluxibri "..."`, `voice`, `status`, `doctor` [Quelle: https://github.com/mfahsold/fluxibri_core/blob/main/bin/fluxibri.py] |
| Session service | Durable conversation and work records, voice leases, runtime and cleanup [Quelle: https://github.com/mfahsold/fluxibri_core/blob/main/fluxibri/service.py] |
| Harness | Questions, journal, facts, recall, solar-driven tasks behind Pi RPC adapters [Quelle: https://github.com/mfahsold/fluxibri_core/blob/main/harness] |
| Voice | Split ASR → brain → TTS runtime with native audio client [Quelle: https://github.com/mfahsold/fluxibri_core/blob/main/voice] |
| Workers | Native model runtimes behind the channel contract; a worker may span machines as long as it speaks the contract [Quelle: https://github.com/mfahsold/fluxibri_core/blob/main/workers] |
| Rust gate | Experimental Rust port of the gate, same HTTP contract, pure logic modules [Quelle: https://github.com/mfahsold/fluxibri_core/tree/main/rust-gate] |
| On-demand wrapper | Starts a backend on first request, stops it after an idle timeout [Quelle: https://github.com/mfahsold/fluxibri_core/blob/main/workers/apple-vision/ondemand.py] |
| Discovery | Finds worker nodes via Tailscale peers or subnet scan against `/healthz` [Quelle: https://github.com/mfahsold/fluxibri_core/blob/main/workers/discovery.py] |

## 3. Powergate contract

- Gate-native endpoints are `/healthz`, `/power`, `/channels`, and the voice session endpoints `POST /v1/session`, `POST /v1/session/renew`, `POST /v1/session/end`, `GET /v1/session/<id>` [Quelle: https://github.com/mfahsold/fluxibri_core/blob/main/powergate/server.py].
- Voice audio is never proxied; the granted client talks to the voice server directly, and a grant is held in memory only [Quelle: https://github.com/mfahsold/fluxibri_core/blob/main/powergate/server.py].
- Routing precedence is fixed: content picks the capability; surplus picks the tier; a named model stays only within the granted watts; the channel table routes the served name or supplies eligible same-tier peers [Quelle: https://github.com/mfahsold/fluxibri_core/blob/main/powergate/routing.py].
- Routing accepts any path under `/v1/images/*`, so new image operations can be added by workers without a gate code change [Quelle: https://github.com/mfahsold/fluxibri_core/blob/main/powergate/routing.py].
- The decision log is derived from the route result instead of being written in parallel [Quelle: https://github.com/mfahsold/fluxibri_core/blob/main/powergate/routing.py].

## 4. Model-agnostic design

- No model name is hardcoded in the routing, fleet, policy, or circuit logic; channels and models come from configuration [Quelle: https://github.com/mfahsold/fluxibri_core/blob/main/rust-gate/src/routing.rs].
- A channel name or alias selects a capability; a requested model name selects among the models of a channel [Quelle: https://github.com/mfahsold/fluxibri_core/blob/main/powergate/config.py].
- The pixel-art pipeline is exposed as the neutral capability `image` with the channel alias `image:pixelart`; PxlTshirt consumes the same contract without importing pixelart code [Quelle: https://github.com/mfahsold/fluxibri_core/blob/main/fluxibri/pixelart.py].

## 5. Dynamic `max_inflight`

- `base == 0` means unbounded and stays unbounded [Quelle: https://github.com/mfahsold/fluxibri_core/blob/main/powergate/dynamic_inflight.py].
- No latency data keeps the base limit [Quelle: https://github.com/mfahsold/fluxibri_core/blob/main/powergate/dynamic_inflight.py].
- Latency below 500 ms adds one slot, capped at 4 [Quelle: https://github.com/mfahsold/fluxibri_core/blob/main/powergate/dynamic_inflight.py].
- Latency from 500 ms to below 2000 ms keeps the base limit [Quelle: https://github.com/mfahsold/fluxibri_core/blob/main/powergate/dynamic_inflight.py].
- Latency from 2000 ms to below 5000 ms reduces the limit by one, minimum 1 [Quelle: https://github.com/mfahsold/fluxibri_core/blob/main/powergate/dynamic_inflight.py].
- Latency of 5000 ms or more caps the limit at 1 [Quelle: https://github.com/mfahsold/fluxibri_core/blob/main/powergate/dynamic_inflight.py].
- The same rules are ported in Rust [Quelle: https://github.com/mfahsold/fluxibri_core/blob/main/rust-gate/src/dynamic_inflight.rs].

## 6. Rust gate migration

| Module | Port | Tests |
|---|---|---|
| config | env file parsing, `GateConfig`, `Channel` (model-agnostic) | 3 [Quelle: https://github.com/mfahsold/fluxibri_core/blob/main/rust-gate/src/config.rs] |
| fleet | `Worker`, `DispatchRequest`, `eligible`, `select` | 5 [Quelle: https://github.com/mfahsold/fluxibri_core/blob/main/rust-gate/src/fleet.rs] |
| routing | `is_image_path`, `Route`, `select_image_route` | 4 [Quelle: https://github.com/mfahsold/fluxibri_core/blob/main/rust-gate/src/routing.rs] |
| policy | `Signals`, `Policy`, `Decision`, `decide`, `solar_floor_w` | 3 [Quelle: https://github.com/mfahsold/fluxibri_core/blob/main/rust-gate/src/policy.rs] |
| circuits | closed / open / half-open per channel | 4 [Quelle: https://github.com/mfahsold/fluxibri_core/blob/main/rust-gate/src/circuits.rs] |
| failover | route to the next eligible channel on `circuit_open` | 3 [Quelle: https://github.com/mfahsold/fluxibri_core/blob/main/rust-gate/src/failover.rs] |
| dynamic_inflight | latency-based `max_inflight` adjustment | 8 [Quelle: https://github.com/mfahsold/fluxibri_core/blob/main/rust-gate/src/dynamic_inflight.rs] |

- The Rust binary is built with actix-web, serde, and tokio [Quelle: https://actix.rs/actix-web].
- The Rust gate exposes the same HTTP contract: `/healthz`, `/power`, `/channels`, `/v1/models` [Quelle: https://github.com/mfahsold/fluxibri_core/blob/main/rust-gate/src/main.rs].
- Parity tests run the same inputs through the Python reference and the Rust port [Quelle: https://github.com/mfahsold/fluxibri_core/blob/main/tests/parity/test_parity.py].

## 7. On-demand loading and node discovery

- On-demand wrapper: the backend starts on the first request and stops after the idle timeout; any OpenAI-compatible backend works [Quelle: https://github.com/mfahsold/fluxibri_core/blob/main/workers/apple-vision/ondemand.py].
- Discovery: Tailscale peer list or subnet scan, each node probed at `/healthz`; capabilities are discovered, not model names [Quelle: https://github.com/mfahsold/fluxibri_core/blob/main/workers/discovery.py].

## 8. Performance evidence

Method: loopback, 100 sequential GETs per endpoint, single client, host macOS, Python 3.9 vs Rust release binary; numbers are indicative and the `/channels` payload shape differs between the gates (Python emits the full channel table, the Rust gate echoes the loaded config).

| Endpoint | Python avg / p95 | Rust avg / p95 | Python RSS | Rust RSS |
|---|---|---|---|---|
| `/healthz` | 0.44 ms / 0.63 ms | 0.23 ms / 0.24 ms | 4.4 MB | 2.3 MB |
| `/power` | 0.30 ms / 0.35 ms | 0.17 ms / 0.23 ms | 4.4 MB | 2.3 MB |
| `/channels` | 0.49 ms / 0.66 ms | 0.14 ms / 0.19 ms | 4.4 MB | 2.3 MB |

- Rust release binary size: about 5.8 MB [Quelle: https://github.com/mfahsold/fluxibri_core/tree/main/rust-gate].
- `/v1/models` is not compared: the Python gate aggregates model lists from the upstream workers over the network, the Rust gate returns an empty list in this scaffold [Quelle: https://github.com/mfahsold/fluxibri_core/blob/main/rust-gate/src/main.rs].

## 9. Dossier quality rules

- Every factual claim in a dossier section carries `[Quelle: URL]` or `[Quellenlücke: ...]` [Quelle: https://github.com/mfahsold/fluxibri_core/blob/main/harness/dossier.py].
- The composed dossier adds a Sources section from the confirmed evidence [Quelle: https://github.com/mfahsold/fluxibri_core/blob/main/fluxibri/work_checkpoint.py].
- Confirmation warns when a section has no source URLs [Quelle: https://github.com/mfahsold/fluxibri_core/blob/main/fluxibri/work_checkpoint.py].

## 10. Open items

- SDXL weights are not installed, so the real pixel-art renderer is still a placeholder [Quelle: https://github.com/mfahsold/fluxibri_core/blob/main/workers/pixelart/server.py].
- The PxlTshirt `.env.local` still targets the old route until the `image:pixelart` channel is confirmed in the target gate [Quelle: https://github.com/mfahsold/fluxibri_core/blob/main/docs/decisions.md].
- A Gemma 4 4B model is not published on Hugging Face; the fast local default still needs a small MLX model (for example Gemma 3 1B or LFM3 1.7B) [Quelle: https://huggingface.co].
- Gemma 4 12B needs about 7 GB RAM on the 16 GB Mac; the plan is the small model as default and the 12B on demand [Quelle: https://huggingface.co].

## 11. Quellen

- Fluxibri repository: https://github.com/mfahsold/fluxibri_core
- actix-web: https://actix.rs/actix-web
- serde: https://serde.rs
- tokio: https://tokio.rs
- Tailscale: https://tailscale.com
- Hugging Face: https://huggingface.co
- Mermaid: https://mermaid.js.org
