---
title: Developer Log 2025-07-19
summary: Devstack uses Docker Redis
updated: 2025-07-19
---

_A relieved hummingbird hovers over the fresh container._

## Outcome
- `fluxibri devstack` now auto-launches `redis/redis-stack-server` when no local binary is found.
- The stack started cleanly on the Raspberry Pi after rebuilding the CLI.

**Takeaway:** Docker-based Redis ensures consistent behaviour across hosts.
