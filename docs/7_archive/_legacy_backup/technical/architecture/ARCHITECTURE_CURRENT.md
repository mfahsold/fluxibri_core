---
title: "Fluxibri Architecture (KubeAI + Petals)"
summary: Canonical overview of the current Fluxibri stack built around the KubeAI production gateway with an optional Petals swarm tier.
updated: 2025-11-11
---

# Fluxibri Architecture (Current State)

> **Status (Nov 2025):** The production stack is anchored by the **KubeAI
> OpenAI-compatible gateway** on K3s. An optional **Petals swarm** adds a
> peer-to-peer tier for very large, energy-aware experiments. Local Docker
> Compose workflows remain for offline development and reuse the exact same
> configuration knobs (`KUBEAI_ENDPOINT`, `PETALS_*`).

## 1. Architectural Overview

- **Clients:** Open WebUI, Cline (VS Code), CLI tools, automation (n8n)
  all speak OpenAI-compatible HTTP.
- **Fluxibri Core Services:** API server, orchestrator, retriever,
  Redis, telemetry exporters. These continue to run locally (Docker
  Compose) and inside K3s for durability.
- **Production inference:** The API server forwards `/v1/*` traffic to
  the **KubeAI gateway** (`https://kubeai.fluxibri.lan/openai/v1`). KubeAI
  manages vLLM model pods (CPU+GPU) and exposes a single OpenAI endpoint.
- **Experimental inference:** Requests tagged for `petals-*` models are
  routed to the **Petals coordinator/gateway** (optional). Nodes join via
  `scripts/petals/join_petals_swarm.sh`.
- **Observability:** Prometheus + Grafana scrape both Fluxibri services
  and the KubeAI namespace; logs flow into Loki.

## 2. Production (K3s + KubeAI) Architecture

```
Users / Tools
    │  (OpenAI HTTP)
┌───▼────────────────────────────────────────────┐
│ Traefik Ingress (k3s)                          │
│  - kubeai.fluxibri.lan (TLS)                   │
└───┬────────────────────────────────────────────┘
    │
┌───▼──────────────────────────────┐
│ Fluxibri API Server (:8100)      │
│  - Auth, request validation      │
│  - Routes llmd-* aliases         │
└───┬──────────────────────────────┘
    │ gRPC/HTTP
┌───▼──────────────────────────────┐
│ Orchestrator (:9000)             │
│  - Cascade + energy signals      │
│  - Chooses KubeAI vs Petals      │
└───┬──────────────────────┬───────┘
    │                      │
    │                      ▼
    │           Petals Gateway (optional)
    │              │  scripts/petals/*
┌───▼────────────────────────────────────────────┐
│ KubeAI Gateway (OpenAI-compatible)             │
│  - Model CRDs (qwen2.5, command-r, llava)      │
│  - Autoscaling via KubeAI operator             │
└───┬──────────────────────┬─────────────────────┘
    │                      │
┌───▼────────────┐  ┌──────▼───────────┐
│ vLLM Pods (GPU)│  │ vLLM Pods (CPU)  │
│ llmd-big/tier  │  │ llmd-micro/small │
└───────────────┘  └──────────────────┘
```

### 2.1 Component Notes

| Component | Responsibility | Notes |
|-----------|----------------|-------|
| Traefik + TLS | Terminates HTTPS, routes to API server and Open WebUI | Certificates issued via `scripts/setup_tls.sh` (SAN includes LAN + DNS). |
| API Server | OpenAI-compatible entry point, auth, schema validation | Forwards `/v1/*` to orchestrator; `KUBEAI_ENDPOINT` is the single source of truth. |
| Orchestrator | Cascade engine, latency + energy aware scheduling | Emits metrics (`cascade_*`, `energy_*`), resolves `llmd-*` → actual model names. |
| KubeAI Gateway | Manages `Model` CRDs, spins vLLM deployments | Operator namespace: `kubeai-system`; configured via Helm values. |
| Model Pods | CPU + GPU pools (Qwen 0.5B-14B, Command-R 35B coding tier) | Autoscale with KEDA; images tagged per commit hash. |
| Observability | Prometheus, Grafana, Loki | Dashboards validate gateway health + Fluxibri services. |

### 2.2 Storage + Networking

- **PVCs:** `kubeai-model-cache`, `warp-core`, `redis-data`, `open-webui`.
- **Secrets:** `llm_hf_token`, `OPENAI_API_KEY` (optional), Petals
  credentials (if enabled).
- **Networking:** All services bind to LAN IPs. Container-to-container
  traffic uses service names (never `localhost`).

## 3. Experimental Petals Tier

```
            Fluxibri Orchestrator
                    │ (petals-70b)
┌───────────────────▼─────────────────────┐
│ Petals Gateway / DHT Coordinator        │
│  - PETALS_COORDINATOR_ADDR              │
│  - PETALS_GATEWAY_URL (HTTP relay)      │
└───────────────┬───────────────┬────────┘
                │               │
        ┌───────▼──────┐ ┌──────▼──────┐
        │ Pi Workers   │ │ Laptop GPU  │
        │  - CPU only  │ │  - CUDA     │
        └──────────────┘ └─────────────┘
                │               │
        ┌───────▼──────┐ ┌──────▼──────┐
        │ Edge Server  │ │ Community   │
        │  - 24/7      │ │  Peers      │
        └──────────────┘ └─────────────┘
```

- Use when workloads request models tagged `petals-*`.
- Health verified via `test_petals_inference.py`.
- Energy-aware by design: nodes can advertise `power_profile=solar` for
  preferential routing.

## 4. Local Development / Offline Mode

```
Laptop / Dev Host
    │ docker compose
┌───▼──────────────────────────────┐
│ API Server  ─┐                  │
│ Orchestrator │──► Optional      │
│ Retriever    │   KubeAI tunnel  │
│ Redis        │                  │
└───┬──────────┴──────────────────┘
    │
    ▼
Local HTTP backends (Ollama for smoke tests)
```

- Compose stack still ships with Ollama + vLLM containers for quick
  validation, but all OpenAI clients are encouraged to point at the
  hosted `KUBEAI_ENDPOINT`.
- `./scripts/quickstart.sh` builds binaries, seeds `.env.local`, and can
  skip backend containers when only docs/tests change.

## 5. Core Components

### API Server

- Listens on `:8100`, mirrors OpenAI schema, enforces optional API keys.
- Maintains compatibility tests via `tests/integration/streaming_test.go`.
- Automatically rewrites legacy `llmd-*` models to their configured
  equivalents under KubeAI (see `docs/technical/guides/Model_Name_Mapping.md`).

### Orchestrator

- gRPC service on `:9000` that tracks cascade metrics, energy profiles,
  and Petals availability.
- Emits structured logs for backend selection decisions.
- Uses Viper-managed config (`config.LoadAll()`) so `.env`, `.env.local`,
  and `config.toml` stay authoritative.

### Retriever + Warp-Core

- Runs on `:9001` with gRPC + HTTP health probes.
- Stores compressed embeddings + MP4 residuals (`warp-core/` PVC).
- Supports distributed embedding fan-out; env vars renamed to
  `EMBED_*` but still honor legacy `LLMD_EMBEDDING_*` for backwards
  compatibility.

### Redis

- Central queue for cascade jobs, energy signals, Petals node metadata.
- Hosted inside Compose for dev and as a StatefulSet in K3s.
- Accessed strictly via `REDIS_URL` (Viper) to honor configuration
  precedence.

### Observability

- Prometheus scrapes Fluxibri + KubeAI namespaces.
- Grafana dashboards checked into `docs/observability/`.
- CLI self-check (`./fluxibri self-check`) tails logs for
  "gateway ready" markers when mTLS blocks direct probes.

## 6. Request + Data Flow

1. **Client request** hits Traefik (`https://kubeai.fluxibri.lan`).
2. Traefik forwards to the Fluxibri API server (`svc/api-server`).
3. API server validates payload, infers `model` alias, and calls the
   orchestrator over gRPC.
4. Orchestrator evaluates energy status, Petals availability, and
   complexity score to select either KubeAI (`llmd-*` tiers) or Petals.
5. For KubeAI: orchestrator issues an HTTP request to
   `${KUBEAI_ENDPOINT}` with the resolved model name (e.g.,
   `command-r:35b-instruct`).
6. KubeAI gateway fans out to the proper vLLM deployment. Responses
   stream back through orchestrator → API server → client.
7. Retriever/embedding workloads follow the same pattern, using
   `EMBED_*` endpoints or Petals when a distributed embedding swarm is
   active.
8. Metrics + traces captured throughout (`cascade_latency_seconds`,
   `petals_request_total`).

## 7. Storage, Networking, and Configuration

| Area | Details |
|------|---------|
| Configuration Hierarchy | `.env` (defaults) → `.env.local` (developer overrides) → environment variables → `config.toml`. Managed by `pkg/config`. |
| Secrets | Stored in `.env.local` locally; in production use Kubernetes secrets (`kubectl create secret ...`). Never commit API keys. |
| Ports | API `8100`, Orchestrator `9000`, Retriever `9001`, Redis `6379`, Petals gateway `31330` (default). |
| TLS | `scripts/setup_tls.sh` issues SAN-aware certs for `orchestrator.local`, `kubeai.fluxibri.lan`, and LAN IPs. KubeAI deployment mounts the certs via Secret. |
| Persistence | K3s uses Longhorn-backed PVCs. Local Compose mounts `./data/*` for Redis + warp-core caches. |

## 8. Migration Notes

- All prior `llm-d` docs now live under `docs/legacy/llm-d/`. Active
  guides reference this architecture page and the KubeAI quick reference.
- Environment variables retain legacy names (e.g., `LLMD_MICRO_ENDPOINT`)
  but resolve to `${KUBEAI_ENDPOINT}/llmd/micro` so older scripts keep
  working.
- Petals tooling is optional; disable by omitting the `PETALS_*`
  variables.
