---
title: gRPC CPU Pipeline
summary: Implementation plan for a CPU-based prompt-to-answer pipeline with streaming.
updated: 2025-07-12
---

*Featherlight messages dart from node to node, weaving a fast response from tiny models.*

This concept outlines a distributed setup that uses **gRPC** to deliver prompt answers on standard CPUs. A scheduler forwards incoming requests to worker nodes, each hosting a lightweight model such as TinyLLaMA or Phi-1.5. Before generating a reply, workers query a **memvid** knowledge store to enrich the prompt with relevant context. Tokens stream back to the client as soon as they are produced.

## Architecture

1. **Scheduler** – receives prompts and selects an idle worker. It performs health checks and balances load across the cluster.
2. **LLM Service** – runs on each node and loads a quantised model via llama.cpp. It contacts the context builder and streams tokens over gRPC.
3. **Context Builder** – fetches related text chunks from memvid so the model has accurate background information.
4. **Memvid Server** – stores embeddings inside an MP4 file and answers semantic search queries in milliseconds.

The scheduler keeps a persistent gRPC connection to each worker. A request triggers the context search and then the model generates tokens sequentially. The worker sends each token through the stream immediately, reducing the time to first byte.

## Reliability

Workers update heartbeat keys so unhealthy nodes are removed automatically. The scheduler retries requests with a different node if a connection fails. All channels use TLS to keep prompts private.

## Takeaway

Streaming with gRPC lets even small CPU models feel responsive. Memvid provides quick context and the scheduler ensures every node shares the workload.
