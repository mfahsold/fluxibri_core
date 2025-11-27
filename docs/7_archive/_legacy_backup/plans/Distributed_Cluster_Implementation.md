*A focused hummingbird sketches the flight path before the swarm
departs.*

# # Goals

-   Deliver a resilient multi-node control plane that retains workers
    despite transient network loss.
-   Enable secure overlay discovery so nodes can join without manual
    YAML edits while keeping offline fallbacks.
-   Extend Honey Badger scheduling with role-aware, energy-informed
    profiles and runtime switches.
-   Graduate the build coordinator into a cancellable, multi-arch,
    multi-agent service that feeds registry metadata.
-   Document the end-to-end operator journey and validate it through
    canary clusters and automated tests.

# # Lab Hardware Baseline

-   Controller: primary development laptop/desktop (current repo host)
    running the orchestrator and registry services.
-   Worker (micro tier): Raspberry Pi 5 (16 GB) running 64-bit
    Ubuntu/raspios with llama.cpp toolchain; target for `pico`/`micro`
    scheduling tests.
-   Worker (small tier): secondary laptop configured for Go +
    Docker/Buildx; doubles as build agent and CPU-heavy worker.

Phase 0 assumes SSH access between all nodes, time synchronisation via
`chrony`/`systemd-timesyncd`, and a shared Git revision (`main` +
distributed plan). Overlay trials will start with LAN connectivity
before enabling WireGuard/Tailscale.

# # Success Metrics

-   NodeRegistry keeps ≥99.5% of healthy workers registered across 24 h
    soak tests; false evictions \<0.5% under packet loss simulation.
-   Overlay bootstrap (WireGuard/Tailscale) ≥90% success across
    five-node lab cluster; failover to `infra/nodes.yaml` completes in
    \<3 min without manual edits.
-   Scheduler profile tests cover ≥20 seeded scenarios with ≥95% correct
    tier/backend assignment and energy-budget compliance.
-   Build coordinator cancels jobs across ≥2 remote agents within 2 s
    and keeps wall-clock build time ≤1.2× single-node baseline for
    amd64+arm64 images.
-   Multi-node operator guide validated by an external dry-run; feedback
    logged and actioned before GA freeze.

# # Phase Breakdown

# ## Phase 0 --- Foundations (Week 0--1)

-   Inventory current registry gRPC services (`RegisterNode`,
    `Heartbeat`, `UpdateHardwareInfo`), Redis TTL behaviour, and file
    fallback.
-   Define CLSTR acceptance tests and seed fixtures for simulated nodes
    and telemetry.
-   Provision canary hardware (1× micro ARM, 1× small CPU, 1× big GPU)
    or virtual substitutes; script harness to toggle ENERGY_MODE and
    overlay availability.
-   Owner: Core platform lead; Support: DevOps for lab setup.

# ## Phase 1 --- Registry Hardening & Telemetry (Week 2--4)

-   Implement gRPC keepalive + backoff defaults on orchestrator server
    and worker clients.
-   Add health probe endpoint (`/healthz` HTTP or `Check` gRPC)
    publishing registry state.
-   Extend heartbeat payload with tier, cache warmness, Joules/token
    rolling average, GPU watt draw, backend labels.
-   Persist metadata in Redis + file backends; add TTL jitter to avoid
    thundering herd.
-   Update metrics exporters (`flux_nodes_active`,
    `flux_tokens_per_joule`, `flux_node_energy_w`) and dashboards.
-   Tests: unit tests for heartbeat marshal/unmarshal, integration test
    covering simulated disconnects, soak script verifying registry
    retention.
-   Deliverable: CLSTR-01 done; changelog entry; docs update
    (`docs/technical/reference/API_Documentation.md` heartbeat schema).

# ## Phase 2 --- Overlay Discovery & Fallback (Week 4--7)

-   Package WireGuard bootstrap (`scripts/overlay/setup_wireguard.sh`)
    with identity labels tied to NodeRegistry entries.
-   Integrate optional Tailscale enrolment; store auth keys in
    `secrets/` with operator guidance.
-   Implement Consul/etcd backend option with TTL heartbeats; wrap in
    configuration flag `FLUXIBRI_REGISTRY_BACKEND`.
-   Ensure overlay metadata (IP, peer ID) recorded alongside LAN
    details; scheduler selects reachable endpoints automatically.
-   Fallback path: when overlay unreachable, nodes revert to
    `infra/nodes.yaml`; orchestrator reconciles entries without manual
    edits.
-   Docs: Operator guide section on overlay bootstrap, failure drills,
    and security considerations.
-   Tests: chaos script toggling overlay availability, verifying
    fallback activation within 3 min.
-   Deliverable: CLSTR-02 completed; sample Consul schema committed
    under `infra/`.

# ## Phase 3 --- Scheduler Profiles & Energy Feedback (Week 6--9, overlaps Phase 2)

-   Define YAML/JSON scheduler profile format mapping roles → tiers,
    preferred backends, cache requirements, energy thresholds.
-   Implement runtime switch:
    `fluxibri orchestrator set-scheduling <profile>` RPC/CLI.
-   Hook Energy Manager telemetry (pv_w, battery_soc, grid_intensity)
    into scheduler weight calculation.
-   Add metrics for profile selection, misroute counts, cache-miss
    reroutes; expose to Prometheus/Grafana.
-   Acceptance: integration suite seeds 20 scenarios verifying
    tier/backend selection, energy compliance, fallback when cache cold.
-   Update docs (`docs/general/backlog.md`, `docs/FutureIdeas.md`,
    `docs/technical/reference/API_Documentation.md`) with new profile
    schema and CLI usage.
-   Deliverable: CLSTR-03 closed; risk log updated.

# ## Phase 4 --- Build Coordinator Upgrade (Week 8--11)

-   Replace HTTP prototype with gRPC streaming endpoints for job
    submission, log streaming, and cancel signals.
-   Implement worker agent registration/status heartbeat tied into
    NodeRegistry metadata (platform labels, toolchain digests).
-   Support platform-aware job routing (amd64/arm64, GPU/CPU) and
    propagate environment hints.
-   Add cancel/timeout handling; ensure partial artefacts cleaned up.
-   Update CLI commands (`fluxibri build submit`,
    `fluxibri build cancel`, `fluxibri build status`); integrate into
    overlay-aware discovery.
-   Tests: integration harness launching mock agents, streaming logs,
    cancel assertions; load test verifying concurrency caps.
-   Deliverable: CLSTR-04 done; docs + diagrams updated.

# ## Phase 5 --- Operator Guide & Validation (Week 11--12)

-   Draft comprehensive multi-node cluster guide covering controller
    setup, worker bootstrap, overlay enrolment, scheduler tuning, build
    coordination, troubleshooting.
-   Include Raspberry Pi + GPU hybrid example with energy-aware
    behaviour walkthrough.
-   Publish Prometheus/Grafana dashboard templates and CLI quick
    commands (`nodes list`, `nodes watch`, `orchestrator health`).
-   Run external dry-run with beta operator; capture feedback and
    iterate.
-   Update `docs/general/backlog.md` item CLSTR-05 to completed; archive
    older instructions if superseded.

# ## Phase 6 --- Feedback Loops & GA Prep (Week 12--14)

-   Finalise integration tests for register/heartbeat/discovery,
    scheduler profiles, build coordinator cancel path; add to CI
    (`make integration-cluster`).
-   Maintain canary cluster for regression; schedule weekly drills
    (overlay loss, energy deficit, worker failure) with playbooks.
-   Gate GA on all metrics meeting success criteria; document remaining
    risks and mitigation plans.
-   Deliverable: CLSTR-06 closed; GA readiness report shared.

# # Dependencies & Risks

-   Requires stable Energy Manager telemetry; add fallback values to
    avoid blocking scheduling decisions.
-   Overlay bootstrap depends on firewall/NAT policies---document
    prerequisites and provide diagnostics (`fluxibri overlay doctor`).
-   Build coordinator streaming needs reliable back-pressure; ensure
    channel limits configurable.
-   Risk of operator overload: mitigate via clear defaults
    (`--profile balanced`) and safe fallbacks.

# # Tracking Matrix

  Backlog ID   Phase     Notes
  ------------ --------- ------------------------------------------
  CLSTR-01     Phase 1   Keepalive/backoff, telemetry, metrics
  CLSTR-02     Phase 2   Overlay bootstrap + Consul/etcd fallback
  CLSTR-03     Phase 3   Scheduler profiles, energy integration
  CLSTR-04     Phase 4   gRPC build coordinator, agents, cancel
  CLSTR-05     Phase 5   Operator guide, dashboards, CLI docs
  CLSTR-06     Phase 6   Tests, canary cluster, GA checks

Takeaway: Follow the phased plan to stand up a resilient distributed
stack, validating each milestone with telemetry, operator docs, and
automated tests before broad rollout.
