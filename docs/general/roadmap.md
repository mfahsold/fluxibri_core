---
title: Development Roadmap
summary: Current roadmap and backlog for Fluxibri.
updated: 2025-09-04
---

# PRD Alignment 2025

*A hummingbird hovers over the bigger map, then darts to milestones.*

This roadmap aligns with the Product Requirements Document without duplicating it. See `docs/Product_Requirements_Document.md` for the full spec.
Key flows: Distributed MoE inference, Local RAG, CLI/Cline integration, Batch answers, and optional Plugins.

KPIs & Release Gates (derived from PRD)
- Recall@10: gate ≥ 0.85 on reference mini‑corpus; F1@10 ≥ 0.80
- P90 latency: < 200 ms target (≤ 400 ms on low‑end) for end‑to‑end ask→answer
- Energy: ≥ 30% better tokens/Joule vs baseline; ≤ 3 J/token standard model
- Offline: core inference + retrieval usable without internet

Phases (summary)
- MVP v0.1 (0–6 m): CLI, FAISS/RedisSearch fallback RAG, LLM inference, Energy Manager
- Beta v0.2 (6–12 m): Warp‑Core prep, QoS‑Governor, NVML telemetry, dataset loaders
- Extension v0.3 (12–18 m): Power‑Budget API, Graph‑Trace export, KG²RAG, 32k context, TPJ monitoring
- 1.0 (18–24 m): 100–300 nodes, Web‑UI, marketplace, cooperative registration

Takeaway: Planning and tests should reference these gates; marketing claims are gated by the same KPIs.

# Roadmap Essentials (v0.2 → v0.4)

See also: Open Technical & Mathematical Questions 2025
- `docs/technical/concepts/Open_Technical_Questions_2025.md`

Sprint | Focus | Key Deliverables
---- | ---- | ----
1 | Core stabilization | Token stream, Health service, central settings
2 | CI & health | GH-Actions, big-worker tests
3 | Energy stub | Wake-on-LAN, Energy API
4 | Container beta | Dockerfiles, Compose
5 | Docs & ADR | design documentation, queue pattern

# Backlog (Stand > v0.2.2)

### Orchestrator (ORC)

| ID | Short description | Prio | Status |
| --- | ---------------- | ---- | ------ |
| ORC-02 | gRPC-Health-Service | P0 | ✔ |
| ORC-03 | New RPCs (GenerateStream, Ping, WakeWorker) | P0 | ✔ |
| ORC-04 | Dynamic node management via NodeRegistry (auto-register, heartbeat) | P2 | |
| ORC-05 | Plugin architecture for connectors (see [Plugin Architecture](../technical/concepts/Plugin_Architecture.md)) | P2 | |
| ORC-06 | Policy engine for energy-aware scheduling and expert routing «ab6903†L130-L145» | P2 | |
| ORC-07 | Heuristic worker picker calling the Energy Manager before dispatch | P2 | |
| ORC-08 | Motivational prefix for each expert before dispatch (store pep IDs in Redis) | P3 | |
| ORC-09 | Fantasy-world prefix and motivational prompt orchestration | P3 | |


### Worker (WRK)

| ID | Short description | Prio | Status |
| --- | ---------------- | ---- | ------ |
| WRK-03 | Real-time token stream in Phi-3 | P0 | ✔ |
| WRK-04 | Connect big worker (Mistral stub) | P0 | ✔ |
| WRK-07 | Enable multi-CPU threading on Pi 5 | P1 | |
| WRK-10 | Autostart via systemd --user | P2 | |
| WRK-12 | Provide AVX2/AVX512 build variants to avoid illegal instruction errors | P2 | |
| WRK-13 | Dedicated GPU worker for vLLM/TensorRT-LLM | P2 | |
| WRK-14 | MoE gating logic and lazy expert loading «d534d6†L11-L18» | P2 | |
| WRK-15 | WebRTC voice gateway with ephemeral tokens | P2 | |

The ultra low power `cmd/worker_micro` worker is still experimental. See the
[Future Features note](../technic../technical/concepts/FutureFeatures.md#ultra-low-power-worker-raspberry-pi-4)
for details.

### Retrieval (CTX)

| ID | Short description | Prio | Status |
| --- | --- | --- | ------ |
| CTX-07 | Embedding-Cache in RedisSearch | P1 | |
| CTX-09 | Table-aware chunking heuristic | P1 | |
| CTX-11 | Benchmark suite: Recall@k & latency | P2 | |
| CTX-14 | LangChain agent for shell tools | P3 | |
| CTX-16 | Cross-encoder reranking for top-k results «3e38ba†L17-L26» | P1 | |
| CTX-17 | Evaluate self-reflective retrieval loop _(Thought Evolve prototype)_ | P2 | |
| CTX-18 | gRPC backchannel: workers fetch context on demand and rerank snippets with a cross-encoder (see **CTX-16**). «e19b7d†L118-L125» | P2 | 🚧 In progress |
| CTX-19 | Evaluate MP4 vector store (Memvid) | P2 | |
| CTX-20 | Reindex Memvid when the battery is full | P2 | |
| CTX-21 | Incremental update of the Memvid index | P3 | |
| CTX-22 | Parallelize HybridRetriever | P3 | |
| CTX-23 | Better hint when Memvid is missing | P2 | **Done** |
| CTX-19b | Evaluate Memvid performance on Raspberry Pi 4 | P2 |
| CTX-24 | Pure Go encoder using ffmpeg bindings | WIP |
| CTX-25 | Integrate HNSW index for Go Memvid store | Done |
| CTX-26 | Evaluate memvid-rs as a high-performance backend | Idea |
| CTX-27 | Prototype FFI wrapper around memvid-rs binary | Idea |
| CTX-28 | Remove legacy Python Memvid tests and references | Idea |
| CTX-29 | Hook Go Memvid stub into context_builder | Idea |
| CTX-30 | Investigate KTX2 as GPU-friendly container | Idea |
| CTX-31 | Prototype active learning with ModAL | Idea |
| CTX-32 | Benchmark KTX2 indexing on Raspberry Pi 5 GPU | Idea |
| CTX-33 | Document CPU fallback using Raspberry Pi 4 cluster | Idea |
| CTX-34 | DRAGIN-style retrieval loop with single retry «29c6e6†L24-L32» | P2 |
| CTX-35 | Integrate faiss or hnswlib for high-performance vector search | WIP |

#### Memvid action plan

1. **CTX-26** – Evaluate `memvid-rs` to decide whether the Rust binary should
   replace the Go stub.
2. **CTX-24** – Pure Go encoder using ffmpeg bindings *(work in progress).* 
3. **CTX-25** – Optional HNSW index behind the `memvid_hnsw` build tag *(implemented 2025‑07‑07).* 
4. **CTX-29** – Integrate the Go stub with `context_builder` for automatic index
   creation.
5. **CTX-30** – Investigate the KTX2 texture format as a GPU-friendly container.
6. **CTX-23** – Clear warning logged when the Memvid backend is unavailable (implemented 2025‑07‑04).
7. **CTX-20** – Trigger a full reindex only when the battery is full.
8. **CTX-21** – Enable incremental updates of the MP4 index.
9. **CTX-19b** – Benchmark performance on Raspberry Pi 4.
10. **CTX-27** – Explore an FFI wrapper around `memvid-rs` if the binary becomes
    a bottleneck.
11. **CTX-28** – Remove any remaining Python test artifacts once the Go version
    stabilises.
12. **CTX-35** – Integrate faiss or hnswlib to speed up the similarity search (CGO wrapper started).
13. **CTX-31** – Prototype active learning with ModAL.
14. **CTX-32** – Benchmark KTX2 indexing on the Raspberry Pi 5 GPU.
15. **CTX-33** – Document CPU fallback using a Raspberry Pi 4 cluster.

More details about experimental ideas such as the [gRPC backchannel](../technic../technical/concepts/FutureFeatures.md#grpc-backchannel), [LangGraph orchestration](../technical/concepts/FutureFeatures.md#langgraph-for-multi-agent-orchestration), and a [predictive energy manager](../technical/concepts/FutureFeatures.md#predictive-energy-manager) can be found in the Future Features document.

### Energy Manager (ENG)

| ID | Short description | Prio |
| --- | --- | --- |
| ENG-02 | Integrate PV forecast API | P1 |
| ENG-04 | Battery degradation learning | P2 |
| ENG-06 | Export Grafana dashboard | P2 |
| ENG-08 | Dynamic tariff integration | P2 |
| ENG-10 | Expose energy metrics via gRPC or Redis | P2 |
| ENG-11 | Predictive scheduling to wake GPU workers «ab6903†L130-L145» | P2 |
| ENG-12 | Prometheus exporter proxy on the Energy Manager | P2 |

### CLI & Tools

| ID | Short description | Prio |
| --- | --- | --- |
| CLI-09 | `Fluxibri run` with live stream | P2 |
| CLI-11 | Naming workshop stub (`Fluxibri workshop [--stream]`) | P3 |
| CLI-14 | Alpha workshop (`alpha-workshop`) | P3 |
| CLI-15 | Alpha name planner (`alpha-name-planner`) | P3 |
| CLI-16 | Document Git LFS partial clone and cleanup | P2 |
| CLI-17 | Document OpenAI-compatible API server | P2 |
| CLI-18 | Run `go vet` and `staticcheck` in `build_everything.sh` when `RUN_TESTS=1`; fail CI on issues | P2 |
| CLI-19 | Roo Code VS Code integration guide, ASCII diagram and connector stub | P3 |

### Vibe Coding (VC)

| ID | Short description | Prio |
| --- | --- | --- |
| VC-01 | Evaluate a dedicated Roo Code plugin for vibe coding sessions. The plugin should start local workers, run tests and highlight progress. | P2 |


### Container & Monitoring

| ID | Short description | Prio | Status |
| --- | --- | --- | --- |
| CNT-10 | Dockerfile + Compose for worker | P3 | ✔ |
| MON-11 | Prometheus-Exporter | P3 | ✔ |
| MON-12 | Central health dashboard aggregating gRPC status | P2 |

### Deployment & K3s

| ID | Short description | Prio |
| --- | --- | --- |
| DEP-01 | Evaluate k3s as lightweight orchestrator | P2 |
| DEP-02 | Provide manifests for orchestrator and workers | P2 |
| DEP-03 | Guide for installing k3s and deploying Fluxibri | P2 |
| DEP-04 | Investigate KubeEdge for federated edge clusters | P2 |

### CI & Testing

| ID | Short description | Prio | Status |
| --- | --- | --- | --- |
| CI-07 | GitHub CI Badge & 85 % Coverage Badge | P1 | ✔ |
| TST-06 | bg_process Fixture CI-Runtime < 60 s | P1 | ✔ |
| QA-08 | Chaos-Monkey-Cron (kill -9 Worker); see [tests/README.md](../technical/tests/README.md) | P1 | |
| QA-10 | RediSearch-Failover-Tests | P2 | ✔ |
| QA-13 | Energy-Regression-Alert via Prometheus Rule | P2 | |
| QA-15 | Windows-Runner-Smoke (optional) | P3 | |

### Build & Release (B-series)
*A sturdy perch keeps our hummingbird steady before each flight.*

| ID | Task | Prio | Effort |
| --- | --- | --- | --- |
| B-1 | Builder config with fixed `HOME`, remote cache and matrix CI | High | 3d |
| B-2 | Switch to official Redis image with configurable module paths | High | 2d |
| B-3 | VectorStore interface with adapters for pgvector, Qdrant and Milvus | High | 5d |
| B-4 | OTEL tracing and metrics for all services | Medium | 4d |
| B-5 | CUDA worker image and K8s device plugin docs | Medium | 6d |
| B-6 | `make doctor` command, bootstrap script and wiki guides | Medium | 2d |
| B-7 | SBOM generation and cosign signatures in CI | Medium | 3d |
| B-8 | Testcontainers based integration tests | Low | 4d |
| B-9 | Helm chart and quick-start video | Low | 4d |

*Takeaway: These build and release improvements align Fluxibri with proven open-source practices.*

**B-series details**

- **B-1** sets `env.HOME` inside BuildKit via `config.toml` and uploads the shared cache to `ghcr.io/fluxibri/buildcache` for arm64 and amd64.
- **B-2** imports Redis Stack modules from the official image so paths stay valid on distroless bases.
- **B-3** creates a `VectorStore` interface under `context_builder` and implements adapters for pgvector, Qdrant and Milvus.
- **B-4** instruments all services with OpenTelemetry and exports traces to Tempo while metrics flow to Prometheus.
- **B-5** ships a CUDA-enabled worker image and documents the Kubernetes device plugin setup.
- **B-6** adds a `make doctor` sanity check and a bootstrap script for new developers.
- **B-7** attaches SBOM data and signs container images with `cosign` during CI.
- **B-8** introduces Testcontainers-based integration tests for a realistic stack.
- **B-9** provides a Helm chart and short demo video.
### Security & Hardening (SEC)

| ID | Short description | Prio |
| --- | --- | --- |
| SEC-01 | TLS support for Buildx TCP connections | P3 |
| SEC-02 | Firewall rules script for worker nodes | P3 |
| SEC-03 | Secrets vault integration | P3 |
| SEC-04 | TLS and optional mTLS for gRPC services | P1 |

### Business & Licensing

| ID | Short description | Prio |
| --- | --- | --- |
| BIZ-01 | Evaluate token-based compute marketplace prototype | P2 |
| BIZ-02 | Define dual-license or pro-module scheme | P2 |
| BIZ-03 | Collect early adopter testimonials for the website | P2 |

## Modular Code Tree (Essentials)

```
fluxibri/
├ orchestrator/  # gRPC-API, CLI, Settings
├ llm_service/   # Worker-Module
├ context_builder/  # Go retriever (RediSearch/Memvid)
├ infra/         # Compose & Deployment
deploy/compose/  # example Compose setup
```

## Best-Practice Foundation

Version pinning with a monthly upgrade slot; Go modules are updated via `go get -u ./...` and `go mod tidy`.
Docker multi-arch Buildx + QEMU (arm64 / amd64).
Systemd restart + Prometheus hooks for all services.

## Go Module Updates

Automated tools like Dependabot or Renovate can open pull requests for outdated dependencies each month. Merge once CI passes or update locally with:

```bash
go get -u ./...
go mod tidy
```

Review breaking changes before bumping major versions.

Full history is preserved in [docs/archive/roadmap_archive.md](archive/roadmap_archive.md).

## Implementation hints

```go
// chooseWorker demonstrates ORC-07 heuristics
func chooseWorker(prompt string) string {
    mode := energy.CurrentMode()
    if mode == "performance" && len(prompt) > 300 {
        return "big"
    }
    return "small"
}
```

```go
// needsExpert is a minimal gate used by WRK-14
func needsExpert(token Token) bool {
    return strings.HasPrefix(token.Text, "<expert:")
}
```
