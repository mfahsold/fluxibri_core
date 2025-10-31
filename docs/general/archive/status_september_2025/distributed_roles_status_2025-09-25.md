---
title: "Distributed Roles Status (2025-09-25)"
summary: Status report on distributed roles progress captured September 25, 2025.
updated: 2025-09-25
---

# # Current State

-   Compose profiles already partition controller surfaces (Redis, llama
    server, orchestrator, API server, retriever) from worker tiers, so
    `fluxibri up --role controller|workers` simply toggles the matching
    Docker Compose profiles (`deploy/compose/docker-compose.yml:3`,
    `deploy/compose/docker-compose.yml:24`,
    `deploy/compose/docker-compose.yml:96`,
    `deploy/compose/docker-compose.yml:124`,
    `deploy/compose/docker-compose.yml:141`).
-   The CLI exposes the same role split through `fluxibri up` flags,
    letting nodes choose `single`, `controller`, or `workers` and wire a
    remote controller address when needed (`cmd/fluxibri/main.go:3128`).
-   Node metadata persists to disk: the registry loads from and writes
    back to `infra/nodes.yaml`/`infra/hardware.yaml`, validates IP+MAC
    pairs, and prunes removed entries while watching both files for
    external edits (`pkg/noderegistry/registry.go:61`,
    `pkg/noderegistry/registry.go:99`,
    `pkg/noderegistry/registry.go:240`,
    `pkg/noderegistry/registry.go:362`).
-   The gRPC service exposes register/list/heartbeat and hardware RPCs
    so the orchestrator can coordinate workers and surface hardware
    snapshots (`pkg/noderegistry/service.go:20`).
-   Workers auto-register, stream heartbeats, and refresh hardware info
    on a timer, relying on env overrides such as
    `HEARTBEAT_INTERVAL_SEC`/`HW_UPDATE_INTERVAL_SEC` when tighter loops
    are necessary (`pkg/simpleworker/simpleworker.go:684`,
    `pkg/workerutil/workerutil.go:272`,
    `pkg/workerutil/workerutil.go:295`).
-   Static seeds still back discovery: `infra/nodes.yaml` keeps
    controller + worker IP assignments for bootstrap, and hardware tiers
    capture GPU availability snapshots (`infra/nodes.yaml:1`,
    `infra/hardware.yaml:1`).
-   Role hints already flow through the LLM path---the protobuf adds a
    `role` field, the orchestrator forwards it into job payloads, and
    Redis queue workers pass the role into generation options for prompt
    shaping (`proto/fluxibri/orchestrator/grpc_api.proto:63`,
    `pkg/orchestrator/server.go:513`,
    `pkg/simpleworker/simpleworker.go:253`).
-   A lightweight build coordinator accepts HTTP job submissions today;
    it front-loads room for platform/registry switches and publishes
    Prometheus metrics, but still runs everything inline on the manager
    (`cmd/build_coordinator/main.go:46`,
    `cmd/build_coordinator/main.go:120`).
-   Architecture notes already anticipate a role-driven overlay: compose
    profiles map onto controller/worker roles, and the roadmap calls for
    WireGuard/Tailscale discovery plus optional Remote Execution once
    the registry is hardened
    (`docs/technical/architecture/Build_And_Distribution_Architecture.md:60`).

# # Next Steps

1.  Harden the NodeRegistry per NET-10 by adding client
    keepalive/backoff defaults, gRPC health probes, and retry-friendly
    logging so short disconnects do not drop workers
    (`docs/general/backlog.md:394`).
2.  Extend heartbeat payloads with tier and cache metadata so the
    orchestrator can place jobs across `large`/`small micro`/`pico`
    pools without manual tagging (`docs/general/backlog.md:231`).
3.  Wire use-case aware dispatch policies---voice/chat/video
    profiles---to steer role selection and expose overrides in CLI/gRPC
    surfaces (`docs/general/backlog.md:232`).
4.  Graduate the build coordinator to a multi-node service with gRPC
    streaming, worker agents, and cancel support, building on the
    existing HTTP prototype and roadmap items
    (`docs/technical/architecture/Build_And_Distribution_Architecture.md:63`).
5.  Ship the planned overlay discovery workflow (WireGuard/Tailscale
    bootstrap + registry/Consul/Serf options) so clusters move beyond
    static IP files
    (`docs/technical/architecture/Build_And_Distribution_Architecture.md:83`).
6.  Fold energy telemetry into scheduling---collect Joules-per-token and
    GPU metadata to feed Honey Badger's placement rules and expose them
    through the registry (`docs/general/backlog.md:403`).
7.  Produce a step-by-step multi-node cluster guide that combines the
    existing worker setup notes with controller/worker orchestration
    flows, bridging today's static YAML instructions with the upcoming
    discovery story (`docs/technical/guides/Worker_Node_Setup.md:24`).

Takeaway: Roles are already modeled end-to-end---from CLI flags and
compose profiles through the orchestrator queue---but the networking
baseline still hinges on static seeds. Finishing NET-10, enriching tier
metadata, and rolling out overlay discovery will unlock automatic
placement, richer policies, and a resilient multi-node story.
