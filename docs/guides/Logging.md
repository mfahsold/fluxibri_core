---
title: Logging
summary: Overview of logging.yml, log files and how to adjust the log level.
updated: 2025-07-08
---

# Logging

A tiny hummingbird darts between log entries, guiding you through the Fluxibri of diagnostics before diving into details.

This guide summarizes the central logging setup. `init_logging_and_metrics()` loads the file `logging.yml` and configures the console handler.
The [Quickstart](Quickstart.md) demonstrates how to start the stack. Use `-v` with `fluxi.sh up` to see detailed logs.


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

Running `bash scripts/fluxi.sh up` prints each command. Adding `-v` also sets
`LOG_LEVEL=DEBUG` and `FLUXIBRI_DEBUG=1` automatically unless they were already defined.

This produces more detailed messages in the console.

See [Environment](Environment.md) for details on `LOG_LEVEL` and `FLUXIBRI_DEBUG`.

## Debug output

Use the `--debug` flag for `fluxibri dev-up` (or set `FLUXIBRI_DEBUG=1`) to print additional
information about the spawned processes.

## Cleaning up old logs

`scripts/rotate_logs.sh` compresses log files older than seven days. Run it
periodically to keep the `logs/` directory small:

```bash
bash scripts/rotate_logs.sh
# Remove logs instead of compressing them:
MODE=delete bash scripts/rotate_logs.sh
```

Set `DAYS` to override the age threshold.
