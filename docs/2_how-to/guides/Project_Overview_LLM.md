---
title: "Fluxibri at a glance"
updated: 2026-01-09
---

# Fluxibri at a glance

Fluxibri is a local-first LLM stack backed by quantized open models that
run entirely on the developer's machine. The default quickstart
provisions **Gemma 3n E2B Instruct (Q4_K_M)** once and reuses it for
both "micro" and "big" queues through `llama.cpp`. Optional profiles
pull ONNX models such as **Phi‑3 Mini** for edge accelerators. Redis
Streams still coordinate jobs between lightweight microservices, and the
gRPC API streams tokens with sub‑5 ms latency on a LAN.

> **Note**: For hands-on steps, see the [Quickstart
> section](../../1_tutorials/quickstart_tldr.md) and [README](README.md) in this
> folder.

The [Energy Manager](../concepts/EnergyManager.md) evaluates PV output
and battery state. In *performance* mode it can wake additional workers
via Wake-on-LAN; in *eco* mode it keeps only the efficient micro worker
online.

Local retrieval is handled by the Go-based context builder. Documents
are embedded and stored in **Warp-Core** by default, with automatic
fallbacks to Memvid and RediSearch when the metadata is unavailable.
Quickstart primes the prerequisites and warms a seed index during
preflight when Warp-Core is active. Setting `CTX_STORE=redissearch` opts
back into the legacy module; `CTX_STORE=memvid` prioritises the MP4
artefacts. Cross-encoder reranking remains on the roadmap, and the
simple Q&A path is active by default. A [LangChain
agent](../concepts/AgentRouting.md) is still planned for multi-step
tasks.

Documentation is under `/docs`. Each markdown file contains a YAML
header with `title`, `summary` and `updated` to keep indexing simple.

# # Roadmap Highlights

-   Token streaming, health service, and quickstart preflight are
    complete.
-   Wake-on-LAN for energy-aware worker bring-up is wired through the
    Energy Manager.
-   Container images and Buildx pipeline stay current via
    `make static`/`quickstart --delegate` flows.
-   Next steps: cross-encoder reranking, dynamic retrieval loops, and
    LangGraph orchestration.

# # Monetization plan

The project targets an **open-core** model (base under Apache-2.0). Paid
modules like "Energy Manager Pro" or the "Reranker Suite" start at
**€49/month** per node. Support packages range from a remote workshop
(€199) to enterprise support (€3,600/year). OEM licensing of
preconfigured hardware is envisioned. Hosted updates and per-user API
tiers are also possible.

------------------------------------------------------------------------

# # Why gRPC?

Fluxibri exposes its API via **gRPC** rather than a classic REST layer.
The binary protocol keeps network overhead small and supports streaming
out of the box. Token responses reach clients with less than 5 ms
latency on the LAN. Protobuf schemas generate typed clients for Go,
Python, and other languages so each service keeps the same contract
without manual HTTP parsing. The CLI mirrors key flows through
`fluxibri up`, `fluxibri devstack`, and `fluxibri api` for quick local
testing.

# # Technical highlights

-   Local-first design with no mandatory cloud services.
-   Energy-aware scheduling that wakes the large model only when solar
    power is available or electricity prices are low. Tariff lookups are
    cached to avoid constant API requests.
-   Modular microservices connected via gRPC for fast token streaming.
-   Optional vector stores (RedisSearch or MP4-based Memvid) for context
    retrieval.

# # Current limitations

-   Most helper tools have been rewritten in Go; only a few optional
    scripts remain in Python.
-   Dynamic retrieval via the gRPC backchannel is experimental and
    disabled by default.
-   The Memvid vector store lacks wide adoption and may change on-disk
    formats.
