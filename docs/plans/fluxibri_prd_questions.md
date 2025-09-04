---
title: Fluxibri PRD Question Set
summary: Consolidated questions to scope, design, and validate the Fluxibri PRD.
updated: 2025-09-02
---

*A small hummingbird circles the scope; we dive into specifics.*

**Vision & Scope**
- Vision: What concrete promise does Fluxibri make (local, private, energy‑efficient) and how will we verify it?
- Answer: these are the 3 core promises yes, we want to verify it with energy usage measurement mechanisms and local llm model installations and usage and optimizing the llm models and RAG for local installation on various machine sizes and plattforms. 
- Target state: Which tasks must Fluxibri reliably support in 12–18 months (not just experimental)?
- Answer: reliable energy management, bare-metal resource optimization of GPU and CPU interference, lokal RAG, multiple LLM use-cases and MoE LLM concept. 
- Out‑of‑scope: Which use cases are explicitly excluded from early releases?
- Answer: out of scope is a comprehensive UI. Fluxibri is the plattform for AI services, it can be accessed via Cline in VS Code or CLI. 

**Users & Use Cases**
- Primary users: Who are the core users (makers, SMB IT, research, edge/IoT) and their jobs‑to‑be‑done?
- Answer:makers, SMB, edge AI, these are very valuable primary users, but prosumers are a good fit as well, as well as creative people who like to have the peace of mind on not wasintgenergy for cloud AI and losing the privacy of their ideas. 
- Priority flows: Which 3–5 end‑to‑end workflows (local RAG, batch answers, chat assistant, evaluation) are highest priority?
- Answer: Priority from 1 (high) to low (3): 2. local RAG, 1. llm MoE distributed interference orchestration (GPU/CPU on various hardware in the network), 3. Fluxibri CLI, 3. Cline Integration
- Offline modes: Which operations must work fully offline and with what degradation rules?
- Answer: Only interference (CPU, GPU need to be offline, crawling and internet research modules are optional), Plugins and API access (i.e. Office 365, etc.) are optional aswell

**Value & Success**
- Value KPIs: Which metrics define success (e.g., Recall@10, P90 latency, tokens/Joule, time saved)?
- Answer: i need to find out these points, please make an assessment on this topics. 
- Release gates: What quantitative thresholds are release‑blocking (e.g., P90<1.5s, Recall@10≥0.85 on reference corpus)?
- Answer: see above answer

**System & Architecture**
- Platforms: Which hardware is officially supported (Ubuntu amd64, Raspberry Pi 5/arm64, Jetson, RTX GPUs)?
- Answer: MVP: Ubuntu, Raspi 5, RTX/AMD CPUs, secondary jetson or similar devices
- Deployments: Which deployment modes are first‑class (devstack/docker‑compose, bare‑metal CLI; Kubernetes later)?
- Answer: bare-metal-cli is prime target, distributed orchestrator secondary orchestrator, kubernets and scaling tertiary
- Interfaces: Which APIs/protocols are stable for external use (gRPC, Redis‑Stack, WebUI) and which remain internal?
- Answer: Fast-HTTP API is external, gRPC, Redis and WebRTC is internal

**Warp‑Core Retrieval**
- Storage design: Do we standardize on YCbCr storage (MP4 frames) + √N context tree, and do we keep FAISS/Parquet as fallback?
- Answer: yes i would like to implement and make Warp-Core default, I stil lsearch for an fallback alternative, which makes sense for Fluxibri until Warp-Core is ready
- Durability: What durability/rebuild strategy applies for the MP4 store (index rebuild, checksums, backups, compaction)?
- Answer: i need to work on this still, make suggestions
- Quality tiers: When do we switch from Y‑only to Y+CbCr (heuristics/thresholds, recall targets, energy budget coupling)?
- Answer: i need to still work on this answer

**Honey Badger Orchestrator**
- Objective: What’s the primary scheduling objective (energy budget, latency SLA, cost) and the tie‑break order?
- Answer: energy budget is the highest priority, if not enough energy is available for the task the user need to be informed or the task needs to be paused, skipped or canceled. the user can decide on what to do if the renewable energy is not available and electricity need to be bought from the net
- Telemetry: Which metrics are collected (NVML power, mJ/token, temperature, RAM) and how do they influence decisions?
- Answer: i need to work on this, make suggestions
- Faults: What recovery/retry policy applies for worker crashes or GPU overload (backoff, circuit breaker, task reroute)?
- Answer: i need t owork on this, i do not have yet an answer

**Models & Quality**
- Defaults: Which base/micro models ship out‑of‑the‑box (e.g., Gemma‑3n E2B) and with what licenses?
- Answer: we could make a updated research on best fitting models
- Evaluation: Which datasets/benchmarks run continuously (HotpotQA, NQ, MS MARCO) and which test tags (`unit`, `integration`, `benchmark`) apply?
- Answer: i have not yet a idea on what this is, please make suggestions

**Security & Privacy**
- Data boundaries: What data can be processed locally vs. external; is “strictly local” a hard requirement for defaults?
- Answer: local storage is always the primary target
- Secrets/TLS: What are the minimum defaults for TLS and secrets (Redis password, gRPC certificates) in dev and prod?
- Answer: i do not yet have anaswers for this question, make suggestions
- PII/GDPR: What deletion, logging, and consent requirements must be met, and where are they enforced?
- Answer: a lokal installation does not need this, but make suggestions for handling this. 

**UX & Configuration**
- Interfaces: Which UIs are primary (CLI, WebUI demo server, API) and which remain developer‑only?
- Answer: CLI and Cline in VS Code, a web ui will be available when these two points are done
- Config surface: Which `.env`/CLI flags are stable and user‑facing (e.g., `MICRO_MODEL_REPO`, `REDIS_*`, `--start-model-server`)?
- Answer make usefull and consolidated suggestions for this topic.
- Onboarding: What is the “happy path” (Quickstart, `setup_fluxibri.sh`, `devstack`) and how do we measure friction?
- Answer: the root readme is the single point of truth and happy path

**Distribution & DevOps**
- Installation: Which installation methods are supported (scripted setup, container images, package managers later)?
- Answer: lokal installation with go scripts and shell scripts. later: formal installation setup wizard
- Quality gates: Which CI checks are mandatory (`pre-commit`, lint, `CGO_ENABLED=1 go test -tags llama`, coverage thresholds)?
- Answer: make usefull suggestions, i do not know
- Multi‑arch: Which build matrices (amd64/arm64) and artifacts do we publish and where (registry, releases)?
- Answer: amd64 and arm64 are needed. we have an registry available. 

**Legal & Governance**
- Licensing: What license applies to code/models/weights and which third‑party licenses are sensitive?
- Answer: make usefull suggestions, atm i consider open source
- Branding/docs: Which Brand Vision and Writing Style Guide rules are mandatory for user‑facing content?
- answer there are some branding topics available. 

**Risks & Roadmap**
- Key risks: What technical risks (GPU decode path, √N tree scaling, Redis bottlenecks) and their mitigations?
- Answer i can not answer this question atm 
- Milestones: What phases lead to GA (MVP → Beta → 1.0) with clear exit criteria?
- Answer a working prototytpe with Cline and CLI would be nice atm. 

*Takeaway: Answering these items yields a crisp PRD with measurable goals, explicit scope, and a testable delivery plan.*

