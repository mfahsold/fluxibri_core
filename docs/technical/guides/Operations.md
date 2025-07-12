---
title: Operations
summary: Housekeeping tasks like log rotation and backups.
updated: 2025-06-24
---

# Operations

Swift wings keep our toolkit in shape. This page collects routine tasks that prevent the log folder from ballooning and ensures backups stay fresh.

## Log rotation

`logs/fluxi.log` captures all script output. Run `scripts/rotate_logs.sh` daily or via a systemd timer. The helper calls `logrotate` using `infra/logrotate.conf` when available and falls back to simple compression.

```bash
bash scripts/rotate_logs.sh
```

The sample configuration keeps five compressed copies and truncates the active file once it grows past one megabyte.

---
Takeaway: schedule the script to keep logs tidy and disk usage predictable.

## Structured JSON logs

To forward entries to Loki or another log collector, enable JSON output for zap:

```bash
LOG_FORMAT=json ./worker_big
```

All services honour this variable. When set to `json`, logs include structured fields like `timestamp`, `level` and `request_id`.

---
Takeaway: flip `LOG_FORMAT` when machines need to chatter in structured prose.

## Multi-stage Docker builds

Hummingbirds dart between branches, and our containers follow a similar dance. Each Dockerfile starts with a builder stage that compiles the Go binaries and the `libllama.a` archive from `llama.cpp`. The final stage only copies these artifacts so the images stay lightweight.

```Dockerfile
FROM golang:1.24 AS gobuild
RUN make -C /src/third_party/llama.cpp libllama.a NO_CUDA=1
RUN go build -o /usr/local/bin/worker_big ./cmd/worker_big

FROM gcr.io/distroless/base-debian12
COPY --from=gobuild /usr/local/bin/worker_big /usr/local/bin/worker_big
COPY --from=gobuild /src/build/libllama.a /usr/local/lib/libllama.a
ENTRYPOINT ["/usr/local/bin/worker_big"]
```
The distroless base keeps the image lean and removes the Python runtime.

Takeaway: build once, copy often—this keeps our wings uncluttered and speeds up every deployment.
