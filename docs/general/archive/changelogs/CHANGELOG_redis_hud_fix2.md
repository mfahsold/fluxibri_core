---
title: "Redis HUD Connection Fix"
summary: "Fixed CLI HUD Redis connection by overriding REDIS_URL in .env.local for host context"
date: 2025-10-16
category: bugfix
---

# Redis HUD Connection Fix (2025-10-16)

## Problem

The CLI's live job progress HUD was failing to connect to Redis with error:
```
[ask] HUD disabled — Redis redis:6379 unreachable (dial tcp: lookup redis on 127.0.0.53:53: server misbehaving)
```

The CLI was trying to connect to the Docker service name `redis:6379` instead of `localhost:6379`.

## Root Cause

**Environment Variable Precedence Issue**:
- `.env` contains `REDIS_URL=redis://redis:6379/0` (correct for Docker containers)
- `.env.local` only set `REDIS_HOST=localhost` and `REDIS_PORT=6379`
- But `REDIS_URL` (when present) takes precedence over `REDIS_HOST`+`REDIS_PORT`
- The CLI inherited the Docker service name from `.env`

**Context Mismatch**:
- Docker containers need: `redis://redis:6379/0` (service name resolution via Docker network)
- Host CLI needs: `redis://localhost:6379/0` (direct connection to exposed port)

## Solution

Override `REDIS_URL` in `.env.local` for the host CLI context:

```bash
# .env.local (for host CLI)
REDIS_URL=redis://localhost:6379/0  # Override for host CLI (containers use redis:// from .env)
REDIS_HOST=localhost
REDIS_PORT=6379
```

This follows the established pattern from `CHANGELOG_tls_orchestrator_retriever_fix.md`:
- `.env`: Global defaults (Docker service names)
- `.env.local`: Host-specific overrides (localhost)
- `docker-compose.yml environment:`: Container-specific overrides (service names)

## Files Changed

1. **/.env.local**:
   - Added `REDIS_URL=redis://localhost:6379/0` override
   - Updated comment to clarify host vs container context
   - Kept `REDIS_HOST` and `REDIS_PORT` for compatibility

## Validation

**Before Fix**:
```bash
$ ./fluxibri ask "test"
[ask] HUD disabled — Redis redis:6379 unreachable (dial tcp: lookup redis...)
```

**After Fix**:
```bash
$ ./fluxibri ask "What is 9 * 6?"
# HUD displays job progress without errors
54
session: 2dee47d4-5890-4c74-b8db-3c36c66e56da
```

**Performance**:
- HUD connection: Instant (no timeout)
- Simple math queries: 4-5 seconds
- No Redis connection errors

## Related Issues

- Follows pattern from `CHANGELOG_tls_orchestrator_retriever_fix.md` (Docker vs host networking)
- Part of ARM64 performance optimization work (Phase 59 Session 5)
- Related to `FIX_SUMMARY_stack_startup_and_api.md` (Docker service networking)

## References

- **Pattern**: `.env.local` overrides for host CLI (this pattern used for `REDIS_URL`, TLS cert paths, service addresses)
- **Precedence**: ENV vars > `.env.local` > `config.toml` > `.env` > Viper defaults
- **Documentation**: `docs/technical/guides/Config_Pattern_Comparison.md`
