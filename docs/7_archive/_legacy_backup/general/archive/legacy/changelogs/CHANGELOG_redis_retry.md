# # Changelog Entry for Manual Integration

**Target**: CHANGELOG.md \[Unreleased\] section

------------------------------------------------------------------------

-   **Fix: Robust Redis Startup with Exponential Backoff Retry ⚡** -
    Added `connectRedisWithRetry()` helper to orchestrator that
    implements bounded retry logic (5 attempts, exponential backoff up
    to 30s max) for Redis connection initialization. Makes startup
    tolerant to slight timing variations and network delays instead of
    failing immediately. Logs each retry attempt at WARN level for
    visibility. Complements Docker Compose healthchecks (already
    implemented) by handling transient connection failures at the
    application layer. Workers already benefit from gRPC retry logic via
    `grpcutil.DefaultDialOptions` and Redis connection pooling with
    timeouts. **Impact**: Orchestrator no longer fails startup if Redis
    takes 2-5 seconds to become available, eliminates "connection
    refused" errors during stack initialization, improves reliability on
    resource-constrained systems. **Configuration**: No user
    configuration required - retry logic automatic with sensible
    defaults (1s → 2s → 4s → 8s → 16s → 30s max).
    (pkg/orchestrator/server.go: added `connectRedisWithRetry()` lines
    129-157, modified `NewServer()` lines 158-167 to use retry logic
    instead of direct connection) (Refs AGENTS.md pipeline hardening
    recommendations)
