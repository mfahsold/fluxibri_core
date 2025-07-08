---
title: Worker Batcher Prototype
summary: HTTP queue for prompt batching via Redis.
updated: 2026-08-07
---

A hummingbird circles a cluster of new flowers, eager to sip them in one go.

This short guide explains the experimental **worker_batcher**.
It enqueues prompts via a small HTTP endpoint and processes them
with a background Go worker. Results are cached by prompt so
identical requests return instantly. When several prompts arrive at
once, the worker now batches them into a single generation call if
the backend allows it.

## Usage

Build the prototype with the `batcherproto` tag and run it once Redis
is available:

```bash
go run -tags=batcherproto ./cmd/worker_batcher
```

POST prompts to `/submit` with a JSON body:

```bash
curl -X POST -d '{"prompt":"hello"}' http://localhost:8091/submit
```

The response contains a `job_id`. Retrieve the answer from the Redis
list `result:<job_id>`.

## Configuration

| Variable       | Purpose                                   |
| -------------- | ----------------------------------------- |
| `BATCHER_PORT` | HTTP port of the batcher (default `8091`) |
| `PROMPT_QUEUE` | Redis list holding pending prompts        |
| `MODEL_PATH`   | Optional model path override              |
| `REDIS_ADDR`   | Redis address (default `localhost:6379`)  |
| `BATCH_SIZE`   | Number of prompts handled per batch       |

## Takeaway

The batcher collects prompts into a simple queue, reuses answers from
its in-memory cache and now groups identical requests into shared
batches. It remains a prototype, but showcases how a lightweight HTTP
service can share one worker across many requests.
