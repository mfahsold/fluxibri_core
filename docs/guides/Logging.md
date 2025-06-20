---
title: Logging
summary: Overview of logging.yml, log files and how to adjust the log level.
updated: 2025-07-08
---

# Logging

This guide summarizes the central logging setup. `init_logging_and_metrics()` loads the file `logging.yml` and configures the console handler.
The [Quickstart](Quickstart.md) demonstrates how to start the stack. Use `-v` with `fluxi.sh up` to see detailed logs.


## Structure of logging.yml

- Console handler with colored output at `DEBUG` level.
- Dedicated loggers for orchestrator and worker processes configure their own levels.
- The `root` logger defaults to `INFO`.

By default logs are also written to `logs/fluxi.log`. Set the `LOG_FILE`
environment variable to change the path or leave it empty to disable file
output. All messages still appear on STDOUT, which keeps container deployments
simple.

## Changing the log level

You can override the root level via the `LOG_LEVEL` environment variable:

```bash
LOG_LEVEL=DEBUG bash scripts/dev_startup.sh
```

Running `bash scripts/fluxi.sh up` prints each command and automatically sets
`LOG_LEVEL=DEBUG` and `FLUXIBRI_DEBUG=1` when the variables are undefined.
Set `LOG_FILE=/tmp/fluxi.log` to choose a different log file or unset it to
avoid writing to disk.

This produces more detailed messages in the console.

See [Environment](Environment.md) for details on `LOG_LEVEL` and `FLUXIBRI_DEBUG`.

## Debug output

Use the `--debug` flag for `fluxibri dev-up` (or set `FLUXIBRI_DEBUG=1`) to print additional
information about the spawned processes.

## gRPC interceptors

Tiny wings beat around each RPC call. The interceptors report the method name, execution time and gRPC status code. When available the zap logger records these details with structured fields including the remote address. Fall back output uses the standard logger.

Set `GRPC_LOGGING=0` to disable this layer for any service or leave the variable empty to keep the logs.

## Cleaning up old logs

`scripts/rotate_logs.sh` compresses log files older than seven days. Run it
periodically to keep the `logs/` directory small:

```bash
bash scripts/rotate_logs.sh
# Remove logs instead of compressing them:
MODE=delete bash scripts/rotate_logs.sh
```

Set `DAYS` to override the age threshold.
