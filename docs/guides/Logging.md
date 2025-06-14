---
title: Logging
summary: Overview of logging.yml, log files and how to adjust the log level.
updated: 2025-07-01
---

# Logging

This guide summarizes the central logging setup. `init_logging_and_metrics()` loads the file `logging.yml` and configures the console handler.

## Structure of logging.yml

- Console handler with colored output at `DEBUG` level.
- Dedicated loggers for orchestrator and worker processes configure their own levels.
- The `root` logger defaults to `INFO`.

By default no log files are written. All output goes to STDOUT, which simplifies
containerized deployments.

## Changing the log level

You can override the root level via the `LOG_LEVEL` environment variable:

```bash
LOG_LEVEL=DEBUG bash scripts/dev_startup.sh
```

This produces more detailed messages in the console.

## Debug output

Use the `--debug` flag for `fluxibri dev-up` (or set `FLUXIBRI_DEBUG=1`) to print additional
information about the spawned processes.
