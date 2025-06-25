---
title: Logging
summary: Overview of the zap based logger and how to capture fluxi scripts.
updated: 2025-07-08
---

# Logging

Fluxibri uses a zap logger that writes to stdout and `logs/fluxi.log` by default.
`fluxi up` redirects its entire shell session to the same file so you can follow each step from bootstrap to server start. Set `LOG_FILE` to choose a different path or leave it empty to disable file output.

`fluxi up` creates the `logs/` directory automatically when it is missing. Earlier releases kept the folder under version control, but we now generate it on startup so your local log history stays private.

## Adjusting the log level

Change the root level via the `LOG_LEVEL` environment variable:

```bash
LOG_LEVEL=DEBUG bash scripts/fluxi.sh up
```

Running with `-v` prints each executed command and automatically sets `LOG_LEVEL=DEBUG` and `FLUXIBRI_DEBUG=1`.

## gRPC interceptors

Tiny wings flutter around each RPC call. The interceptors log method name, duration and status code. When zap is available the information is structured; otherwise the standard logger prints it.

## Cleaning up old logs

`scripts/rotate_logs.sh` compresses log files older than seven days:

```bash
bash scripts/rotate_logs.sh
# Remove logs instead:
MODE=delete bash scripts/rotate_logs.sh
```

Set `DAYS` to change the threshold. The cleanup helper `reset_repo_keep_models.sh` now keeps the `logs/` directory so your history remains intact.
It also resets `third_party/llama.cpp` to the tracked revision so debug builds stay reproducible.

## Future improvements

Upcoming releases aim to unify the logging format across all services. Planned steps:

- **Correlation IDs** – attach a request identifier in the gRPC interceptors so a single query can be traced across orchestrator and workers.
- **JSON output** – expose `LOG_FORMAT=json` to switch zap into structured mode for easier ingestion by tools like Loki.
- **Central aggregator** – document how to forward logs to a local Loki instance with Promtail.
  A sample `docker-compose.logging.yml` will spin up Loki and Promtail so the
  entire flock of services can share one nest for log storage.


---
Takeaway: check `logs/fluxi.log` after each run or customise `LOG_FILE` to keep an archive of every startup.
