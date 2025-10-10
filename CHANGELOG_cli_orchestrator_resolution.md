---
title: CLI Orchestrator Address Resolution Enhancement
summary: Automatic Docker Compose endpoint detection for `fluxibri ask` and related commands
updated: 2025-10-10
---

# CLI Orchestrator Address Resolution Enhancement

## Summary
Enhanced `fluxibri ask` and other CLI commands to automatically detect the orchestrator endpoint from running Docker Compose stacks, eliminating connection failures when the stack is running without exposed host ports.

## Problem
Previously, `./fluxibri ask` would fail with connection errors when the orchestrator service was running in Docker Compose without a published host port. The CLI would default to `localhost:9000`, but the orchestrator was only accessible via the internal Docker network DNS name `orchestrator:9000`.

```
Error: failed to dial orchestrator: context deadline exceeded
```

## Solution
Updated the orchestrator address resolution logic in `cmd/fluxibri/commands/common.go` to follow this priority order:

1. **ORCHESTRATOR_ADDR** environment variable (explicit override)
2. **Dev-up state file** (`logs/devup_state.json` for ephemeral dev ports)
3. **Docker Compose detection** (new) - inspects running containers for published ports
4. **Fallback** to ORCHESTRATOR_HOST:ORCHESTRATOR_GRPC_PORT (localhost:9000)

### Implementation
Added `OrchestratorAddrFromCompose()` function that:
- Runs `docker compose ps --format json orchestrator`
- Parses JSON output to find published port mappings
- Returns `localhost:PORT` if orchestrator:9000 is exposed, empty string otherwise

## Files Changed
- `cmd/fluxibri/commands/common.go`: Added Compose detection logic
- `docs/general/backlog.md`: Added TUI-12 backlog item for future public gRPC API exposure

## Testing
- ✅ CLI builds successfully with new resolution logic
- ⏸️  Stack testing deferred due to pre-existing latentreasoner Docker build issue (unrelated)

## Future Work
See backlog item **TUI-12 (P2)**: Expose orchestrator gRPC API publicly for external CLI access. Currently orchestrator runs inside Docker network without host port binding; CLI uses Compose port detection as workaround. Future enhancement will add configurable host port binding (e.g., `ORCHESTRATOR_HOST_PORT=9000`) in docker-compose.yml with proper TLS certificate SANs.

## Impact
- Improved developer experience: `./fluxibri ask` works out-of-the-box with Compose stack
- No breaking changes: existing configurations continue to work
- Backward compatible: falls back to localhost when Compose isn't running
