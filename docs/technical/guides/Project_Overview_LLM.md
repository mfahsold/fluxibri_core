---
title: LLM Project Overview
summary: Short repo-wide overview for language models.
updated: 2025-07-10
---

# Fluxibri at a glance

Fluxibri is a local-first LLM stack. Two quantized models handle requests: **Phi‑1.5** for small prompts and **Mistral 7B** for demanding tasks. Redis Streams coordinate jobs between lightweight microservices. A gRPC gateway streams tokens with <5 ms latency in the LAN.

> **Note**: For hands-on steps, see the [Quickstart section](../../README.md#quickstart) and [README](README.md) in this folder.

The [Energy Manager](../concepts/EnergyManager.md) evaluates PV output and battery state. In *performance* mode it can wake the large worker via Wake-on-LAN. In *eco* mode only the efficient worker runs.

Local retrieval is handled by a small Go service. Documents are embedded and stored in **RediSearch**. An experimental **Memvid** backend saves embeddings in an MP4 file for large collections. Cross‑encoder reranking is planned. The simple Q&A path is active by default; a [LangChain agent](../concepts/AgentRouting.md) for multi-step tasks is planned.

Documentation is under `/docs`. Each markdown file contains a YAML header with `title`, `summary` and `updated` to keep indexing simple.

## Roadmap Highlights

- Token streaming and health service complete.
- Wake-on-LAN for large model.
- Container images and Buildx pipeline.
- Future: cross-encoder reranking, dynamic retrieval loops, LangGraph orchestration.

## Monetization plan

The project targets an **open-core** model (base under Apache-2.0). Paid modules like "Energy Manager Pro" or the "Reranker Suite" start at **€49/month** per node. Support packages range from a remote workshop (€199) to enterprise support (€3,600/year). OEM licensing of preconfigured hardware is envisioned. Hosted updates and per-user API tiers are also possible.

---

## Why gRPC?

Fluxibri exposes its API via **gRPC** rather than a classic REST layer. The binary protocol keeps network overhead small and supports streaming out of the box. Token responses reach clients with less than 5&nbsp;ms latency on the LAN. Protobuf schemas generate typed clients for Go, Python and other languages so each service can evolve without manual HTTP parsing.

## Technical highlights

- Local-first design with no mandatory cloud services.
- Energy-aware scheduling that wakes the large model only when solar power is available or electricity prices are low. Tariff lookups are cached to avoid constant API requests.
- Modular microservices connected via gRPC for fast token streaming.
- Optional vector stores (RedisSearch or MP4-based Memvid) for context retrieval.

## Current limitations

- Most helper tools have been rewritten in Go; only a few optional scripts remain in Python.
- Dynamic retrieval via the gRPC backchannel is experimental and disabled by default.
- The Memvid vector store lacks wide adoption and may change on-disk formats.
