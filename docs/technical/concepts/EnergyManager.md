---
title: "Concept: Energy Manager"
summary: Explains the energy manager, its helpers and how the appropriate worker is selected.
updated: 2025-07-23
---

# Energy Manager

The **Energy Manager** decides which LLM worker is active. It evaluates battery and PV data and classifies them into the modes `eco`, `balanced`, and `performance`. Sufficient solar power can even wake the large worker via Wake-on-LAN.
Its output drives the worker choice in the orchestrator; see [Orchestrator overview](../guides/Orchestrator.md) for details.
For a deeper discussion of CPU and GPU trade-offs, see [CPU/GPU Interplay](CPU_GPU_Interplay.md).
When surplus power is available, the manager can also activate the
[P2P Token Marketplace](P2PTokenMarketplace.md) so users earn or donate tokens.
When following the [Quickstart section](../../README.md#quickstart), the service starts automatically with the rest of the stack.

For the environment variables that control these decisions, see the [Environment guide](../guides/Environment.md).

## Files

- `cmd/energy_manager/main.go` reads sensor data and categorizes them using thresholds.
- `pkg/wol` provides a helper to send Wake-on-LAN magic packets.

## Sensor Data and Thresholds

The Go command now fetches metrics via the orchestrator's `APIFetcher` service. It
connects to the gRPC endpoint defined by `ORCHESTRATOR_HOST` and
`ORCHESTRATOR_GRPC_PORT` and requests the URLs from `ENERGY_ENDPOINT`,
`ENG_PV_FORECAST_URL` and `ENG_TARIFF_URL` through that service. Expected JSON
fields include `pv_w` (current PV output) and `battery_soc` (battery state).
Centralising the HTTP requests keeps the network surface small and allows future
rate limiting. The classification is based on the environment variables:

- `ENG_ECO_THRESH` and `ENG_ECO_PV`
- `ENG_PERF_THRESH` and `ENG_PERF_PV`
- `ENG_ECO_PRICE` and `ENG_PERF_PRICE`
- `ENG_TARIFF_URL` for dynamic electricity prices
- `ENG_TARIFF_CACHE_MIN` controls how long price data is cached

If the SOC is below `ENG_ECO_THRESH` **or** the PV power is below `ENG_ECO_PV`, `eco` is returned. If both values exceed the performance thresholds, the mode is `performance`. Otherwise `balanced` applies.

Metrics retrieval now retries temporary HTTP errors with exponential backoff (up to three attempts). When all retries fail, the previous mode is returned to avoid unnecessary switches. Price data from `ENG_TARIFF_URL` is optional but can override the mode when rates are exceptionally high or low. The tariff reader caches values for the period defined by `ENG_TARIFF_CACHE_MIN` to reduce API load and jitter.

## Hooks

The `wol` package exposes a single function:

- `SendMagicPacket(mac, ip, port)` broadcasts a Wake-on-LAN packet.

## Flow

The following sequence diagram sketches how the energy status influences worker selection:

```mermaid
sequenceDiagram
    participant C as Client
    participant O as Orchestrator
    participant E as EnergyManager
    participant S as Worker-S
    participant L as Worker-L

    C->>O: Generate(prompt)
    O->>E: get_energy_status()
    E-->>O: eco/balanced/performance
    alt performance
        O->>E: wake_worker(L)
        O->>L: job.big
    else eco or balanced
        O->>S: job.small
    end
```

This process will be expanded in the future. Today the CLI already uses the return value of `get_energy_status()` and selects the large worker when in `performance` mode.

## Manual override via RPC

*With a whisper of wings we can guide our tiny conductor.* The energy manager now exposes `SetEnergyMode` on its own gRPC port. Set `ENERGY_MANAGER_GRPC_PORT` (default `9101`) and send a request to change the active mode. The next polling cycle forwards the update to the orchestrator so scheduling adapts instantly.

With this hook in place the orchestrator now steers jobs accordingly: eco and balanced
prefer CPU workers, while performance wakes the GPU nodes. The mode change takes
effect as soon as the energy manager forwards the update.

**Takeaway:** a lightweight RPC keeps control nimble without tweaking environment files.

## Memvid index cycles

When batteries brim or sunshine floods in, the Energy Manager nudges Fluxibri to
rebuild the central memvid graph. This refresh folds in recent prompts and
document changes, letting Alpha Evolve refine its strategies without wasting
power. During eco mode the manager defers heavy rebuilds and only appends new
segments so the system stays responsive.
