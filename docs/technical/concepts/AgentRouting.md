---
title: Two Routes
summary: Lightweight Q&A pipeline vs. LangChain agent for complex tasks
updated: 2025-07-17
---

*A watchful hummingbird chooses the gentlest path.*

# Dual Routing

Fluxibri can process requests via two paths. A Go-based orchestrator coordinates
both workflows:

1. **Simple Q&A** – the default path for short questions. The `cmd/orchestrator`
   binary handles retrieval and prompt assembly (up to `CTX_TOP_K` snippets)
   before sending the job to the worker via RPC. See [Orchestrator Overview](../guides/Orchestrator.md) for the RPC details. No persistent conversation state exists.
2. **LangChain agent** – for multi-step tasks. A planned `AgentExecutor`
   uses tools like shell commands or web search and stores its history in Redis.
   This path typically wakes the large worker once the energy manager reports
   `performance` mode.

The current code only implements the simple route. Passing `--langchain`
enables additional reasoning steps. A full agent subsystem is outlined in backlog items such as **CTX-14**. See the [backlog](../../general/backlog.md) for more context.

## Energy-aware routing

The [Energy Manager](EnergyManager.md) decides whether the energy-efficient
worker (Phi-3 Mini) suffices or the more powerful worker may be woken up.
Index rebuilds occur only if `ctx_rebuild_allowed` is `True`. In performance mode
the Memvid adapter updates the MP4 index automatically (see **CTX-20**).

*Takeaway: a dual route keeps basic Q&A speedy while leaving room for complex tasks.*
