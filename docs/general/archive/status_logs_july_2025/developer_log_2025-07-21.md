---
title: Developer Log 2025-07-21
summary: Orchestrator health check signals Redis downtime
updated: 2025-07-21
---

_A cautious hummingbird tests the air before taking flight._

## Outcome
- `startHealthWatch` sets the gRPC health status to `NOT_SERVING` until Redis responds.
- A new test `TestHealthRedisDownStartup` verifies the orchestrator reports `NOT_SERVING` when Redis is unavailable at startup.

**Takeaway:** Immediate feedback about Redis downtime prevents false success signals during boot.
