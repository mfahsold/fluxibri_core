---
title: "# Introduction"
updated: 2026-01-09
---

# # Introduction

This document provides a high-level overview of the gRPC interfaces for
the core services within Fluxibri. Each service has a specific role and
exposes a set of RPCs for interaction. For detailed information about
each service, please refer to the individual API guides linked below.

All service definitions are located in the `proto/fluxibri/` directory.

# # Service-Specific API Guides

Here are the detailed API documentation pages for each core service:

-   **Orchestrator Service**
    - The central coordinator that handles user queries, manages
        worker nodes, and orchestrates the flow of tasks between
        different components. (API details documented in AGENTS.md)
-   **Voice Service**
    - Provides APIs for speech-to-text (STT), text-to-speech (TTS),
        and a complete voice-ordering pipeline. (API details documented in AGENTS.md)
-   **LLM Service**
    - The direct interface to the language models, responsible for
        handling prompt generation in a streaming fashion. (API details documented in AGENTS.md)
-   **Honeybadger Service**
    - The energy-aware negotiator that makes scheduling decisions
        based on a global power budget and bids from workers. (API details documented in AGENTS.md)

By reviewing these documents, the Integrations team can get a
comprehensive understanding of how to interact with the `fluxibri_core`
stack.

For a consolidated, integration-focused view across all services (ports,
TLS, Redis keys, and streaming patterns), see:
`../interfaces/Fluxibri_Core_Interfaces.md`.
