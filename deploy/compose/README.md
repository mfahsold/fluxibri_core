---
title: "Local App/Integration Compatibility Profile"
summary: "Optional Compose applications around the native workstation and K3s inference runtimes"
updated: 2026-08-29
---

# Local App/Integration Compatibility Profile

`deploy/compose/docker-compose.yml` is an optional application and integration
profile. It is not the canonical workstation inference runtime and it does not
replace the K3s cluster stack.

## Runtime ownership

| Path | Purpose | Host endpoint | Lifecycle |
| :--- | :--- | :--- | :--- |
| Native Pi + llama.cpp | Canonical local workstation inference | `127.0.0.1:8080` | `scripts/ops/local-pi.sh` and `integrations/pi/runtime.lock.json` |
| Compose llama-box + LiteLLM | Temporary application-smoke compatibility | llama-box on `127.0.0.1:${LEGACY_LLAMA_BOX_PORT:-18080}` | Retain until UI and Cognee smokes use the native adapter |
| K3s inference | Cluster services and distributed inference | Cluster-owned | `deploy/k3s/`; unchanged by local consolidation |

Pi never connects to the Compose llama-box. Inside the Compose network,
LiteLLM deliberately continues to use `http://llama-box:8080/v1`; only the host
publication moved to the dedicated loopback compatibility port.

## Validate without starting containers

From the repository root:

```bash
docker compose -f deploy/compose/docker-compose.yml config --quiet
docker compose -f deploy/compose/docker-compose.yml config --services
docker compose -f deploy/compose/docker-compose.yml config --profiles
docker compose -f deploy/compose/docker-compose.yml config --volumes
bash scripts/checks/check-local-runtime-consolidation.sh
```

These commands resolve repository configuration only. They do not start a
container or remove a volume.

## Explicit compatibility use

Use this path only for an application integration that still depends on the
Compose LiteLLM route:

```bash
cd deploy/compose
docker compose up -d litellm llama-box
```

Optional application groups remain profile-gated:

```bash
docker compose --profile ui up -d open-webui
docker compose --profile cognee up -d
```

Inspect every published port before running this profile on a shared host.
Stopping the profile with `docker compose down` does not authorize deleting
named volumes.

## Model contract

The Compose llama-box still expects its compatibility GGUF under `models/`.
That model is not the canonical workstation quality model. See
[`models/README.md`](models/README.md) and the immutable native runtime contract
in [`../../integrations/pi/runtime.lock.json`](../../integrations/pi/runtime.lock.json).

## Retirement condition

Remove Compose llama-box and `litellm-config.yaml` only after Open WebUI and
Cognee application smokes pass against a safe native-host adapter. The decision
and rollback evidence live in
[`../../docs/3_reference/Local_Runtime_Consolidation_Inventory.md`](../../docs/3_reference/Local_Runtime_Consolidation_Inventory.md).
