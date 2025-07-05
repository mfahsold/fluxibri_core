---
title: Prompt-to-Answer Pipeline
summary: Short walk-through from user prompt to streaming answer.
updated: 2025-07-05
---

A tiny hummingbird whispers a question and our stack buzzes into motion.

This document describes how Fluxibri transforms a raw prompt into a final answer.

## Flow overview

1. **Orchestrator** – gRPC clients call `Generate` on the orchestrator. The request contains the prompt text and an optional flag to translate the question first.
2. **Retrieval** – The orchestrator queries the `retriever` service with the prompt (or its translated form) to fetch relevant document snippets.
3. **Prompt assembly** – `assemblePrompt` merges the system prompt, retrieved snippets and the cleaned question.
4. **Queueing** – A job ID is generated and the combined prompt is pushed to the Redis stream of the selected worker (`worker_micro`, `worker_small` or `worker_big`).
5. **Generation** – The worker loads the assigned model via `llm_service`. It streams tokens back to Redis on the `stream:<jobID>` channel and stores the final text under `result:<jobID>`.
6. **Streaming reply** – The orchestrator subscribes to `stream:<jobID>` and forwards every token to the client. When the result key appears it sends an end-of-stream marker.

This simple loop forms the current prompt-to-answer path. Optional API fetchers or backchannel plugins hook into the orchestrator before step 4 to enrich the prompt.

## Takeaway

From prompt to context and back again, Fluxibri keeps the journey short so answers arrive without delay.
