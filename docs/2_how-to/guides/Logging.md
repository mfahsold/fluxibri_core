---
title: "Logging"
updated: 2026-01-09
---

# Logging

Fluxibri uses a zap logger that writes to stdout and `logs/fluxi.log` by
default. `fluxibri up` redirects its entire shell session to the same
file so you can follow each step from bootstrap to server start. Set
`LOG_FILE` to choose a different path or leave it empty to disable file
output.

`fluxibri up` creates the `logs/` directory automatically when it is
missing. Earlier releases kept the folder under version control, but we
now generate it on startup so your local log history stays private.

# # Adjusting the log level

Change the root level via the `LOG_LEVEL` environment variable:

``` bash
LOG_LEVEL=DEBUG ./fluxibri up
```

Running with `-v` prints each executed command and automatically sets
`LOG_LEVEL=DEBUG` and `FLUXIBRI_DEBUG=1`.

Set `LOG_FORMAT=json` to emit structured JSON lines instead of colourful
text. This makes it easier to ship logs to tools like Loki.

# # gRPC interceptors

Tiny wings flutter around each RPC call. The interceptors log method
name, duration and status code using zap. The global logger must be
initialised by every binary before gRPC traffic hits these helpers.

# # Cleaning up old logs

`scripts/rotate_logs.sh` compresses log files older than seven days:

``` bash
bash scripts/rotate_logs.sh
# Remove logs instead:
MODE=delete bash scripts/rotate_logs.sh
```

Set `DAYS` to change the threshold. The cleanup helper
`reset_repo_keep_models.sh` now keeps the `logs/` directory so your
history remains intact. It also resets `third_party/llama.cpp` to the
tracked revision so debug builds stay reproducible.

# # Future improvements

Recent releases already attach a request identifier via the gRPC
interceptors so a single query can be traced across orchestrator and
workers. Aggregation is straightforward when you:

-   set `LOG_FORMAT=json` to switch zap into structured mode for easier
    ingestion by tools like Loki.
-   run the `docker-compose.logging.yml` stack so the entire flock of
    services can share one nest for log storage.

Start the stack with:

``` bash
docker compose -f docker-compose.logging.yml up -d
```

Promtail watches the `logs/` directory and forwards entries to
`http://localhost:3100`.

# # Shared Log Storage

Every wingbeat counts when logs flutter into one place. Set
`LOG_FILE=/mnt/fluxshare/logs/fluxi.log` so each node writes to the
shared volume. Update `promtail-config.yml` so the `__path__` label
reads from `/mnt/fluxshare/logs/*.log`.

Mount `/srv/fluxshare` with `scripts/mount_model_cache.sh` to create the
log directory before starting the stack. This ensures Promtail can pick
up `/srv/fluxshare/logs` right away.

# ## Example `.env`

``` bash
# Local log file
LOG_FILE=logs/fluxi.log

# Write orchestrator logs to the network share
# LOG_FILE=/mnt/fluxshare/logs/orchestrator.log
```

------------------------------------------------------------------------

Takeaway: check `logs/fluxi.log` after each run or customise `LOG_FILE`
to keep an archive of every startup.
