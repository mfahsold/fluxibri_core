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
