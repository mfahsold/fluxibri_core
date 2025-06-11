---
title: Logging
summary: Overview of logging.yml, log files and how to adjust the log level.
updated: 2025-06-07
---

# Logging

This guide summarizes the central logging setup. `init_logging_and_metrics()` loads the file `logging.yml` and configures all handlers.

## Structure of logging.yml

- Console handler with colored output at `DEBUG` level.
- Rotating file handlers under `logs/` (5 MiB each, five backups).
- Dedicated loggers for orchestrator and worker processes use separate files.
- The `root` logger defaults to `INFO`.

## Log files

| File | Purpose |
| --- | --- |
| `logs/app.log` | Messages from the orchestrator and general code |
| `logs/worker_small.log` | Logs from the small worker |
| `logs/worker_big.log` | Logs from the big worker |
| `logs/worker_ctx.log` | Context builder and context worker |
| `logs/self_rag.log` | Self-RAG worker |
| `logs/agent.log` | Agent runner |

The `logs/` directory is created automatically at startup.

## Changing the log level

You can override the root level via the `LOG_LEVEL` environment variable:

```bash
LOG_LEVEL=DEBUG go run ./cmd/fluxibri dev-up
```

This produces more detailed messages in both the console and the log files.
