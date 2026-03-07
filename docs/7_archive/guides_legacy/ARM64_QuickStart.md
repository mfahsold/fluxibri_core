---
title: "ARM64 QuickStart"
summary: "ARM64 QuickStart documentation for Fluxibri. (Specialized hardware guide)"
updated: 2026-03-07
---

# 🚀 Fluxibri ARM64 Quick Start

> Note: This guide is *hardware-specific*. New developers should start with the "Developer Quickstart" (3–5 minutes): `../dev/Developer_Quickstart.md`, then return here for ARM64-specific instructions and troubleshooting.

# # Prerequisites Verified ✅

``` bash
# Check architecture
uname -m  # Should show: aarch64

# Verify llama-server built
ls -lh third_party/llama.cpp/build/arm64/bin/llama-server
# Should exist: 3.9MB binary
```

# # Start Services (3 Steps)

# ## 1. Start llama-server

``` bash
cd third_party/llama.cpp/build/arm64

# Start in background
nohup ./bin/llama-server \
  -m ~/fluxibri-models/mistral-7b-instruct-v0.2/mistral-7b-instruct-v0.2.Q4_K_M.gguf \
  --host 0.0.0.0 \
  --port 8081 \
  --ctx-size 4096 \
  > /tmp/llama-server.log 2>&1 &

# Verify health
curl http://localhost:8081/health
# Expected: {"status":"ok"}
```

# ## 2. Launch the Fluxibri stack (TUI-first)

``` bash
cd ~/fluxibri_core
./fluxibri up
```

-   Default start: pick **Quick Up** in the TUI menu.
-   Headless automation: `./fluxibri up --non-interactive` (same flow,
    no TUI).
-   Smoke-check before reporting issues: `./fluxibri up --preflight`.

> ⚠️ Only fall back to direct `docker compose` commands when the TUI
> cannot run (for example, no TTY available during emergency triage). In
> that case, mirror the profile the TUI would select:
>
> ``` bash
> cd ~/fluxibri_core
> docker compose -f deploy/compose/docker-compose.yml --profile single up -d
> ```

# ## 3. Run a quick inference check

``` bash
./fluxibri ask "hello arm64"
```

# # Stop Services

``` bash
# Stop stack via CLI (preferred)
./fluxibri down

# Stop llama-server
pkill llama-server
```

Fallback (no CLI available):

``` bash
docker compose -f deploy/compose/docker-compose.yml --profile single down
```

# # Health Checks

``` bash
# llama-server
curl http://localhost:8081/health

# Redis
redis-cli -p 6379 ping

# Docker containers
docker ps

# Fluxibri self-check
REDIS_PORT=6379 ./fluxibri self-check
```

# # Troubleshooting

  ---------------------------------------------------------------------------------
  Problem                           Solution
  --------------------------------- -----------------------------------------------
  "exec format error"               Use local llama-server (not Docker)

  Port 8081 busy                    Change port in .env:
                                    `LLAMA_SERVER_ENDPOINT=http://localhost:8082`

  Redis connection refused          Set: `REDIS_PORT=6379` in .env

  Build fails with C++ linker       Verify: `echo $CGO_LDFLAGS` ends with
  errors                            `-lstdc++`
  ---------------------------------------------------------------------------------

# # Documentation

-   Full guide: [Cross_Platform_Build_Guide.md](../../3_reference/Cross_Platform_Build_Guide.md)
-   Test results: `docs/5_development/testing/ARM64_Setup_Test_Results_2025-10-04.md`
-   TUI fixes: [7_archive/fixes/TUI_and_Linker_Fixes_2025-10-04.md](../../7_archive/fixes/TUI_and_Linker_Fixes_2025-10-04.md)

# # Performance

-   llama-server CPU: \~26% idle, 60-80% during inference
-   llama-server Memory: \~3GB for Q4_K_M model
-   Stack startup: \~19 seconds
-   All services running on native ARM64 (no emulation)

------------------------------------------------------------------------

✅ **Validated on:** ThinkPad T14s Gen 6 (ARM64), Ubuntu 24.04,
2025-10-04
