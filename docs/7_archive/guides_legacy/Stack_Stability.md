---
title: "# Redis connections"
updated: 2026-01-09
---

*A nimble hummingbird steadies each wingbeat for a smoother flight.*

# # Redis connections

-   The base config uses `PoolSize` 20 and `PoolTimeout` 5 seconds.
    Increase both when go-redis faces heavy load.
-   Set `GOMAXPROCS` appropriately so the default pool
    (10× `GOMAXPROCS`) doesn't starve under heavy concurrency.
-   Close `PubSub` or temporary connections once finished so they return
    to the pool.
-   Watch for blocking commands via `SLOWLOG` and release idle
    connections.
-   Set gRPC keepalive parameters and context timeouts so stalled calls
    fail fast.

# # Redis containers

-   Prefer the official `redis/redis-stack-server` image.
-   Mount a configuration file and persist `/data` with the `redis_data`
    volume.
-   Enable `requirepass` or ACLs when binding to `0.0.0.0`.

# # Streams for workers

-   Use consumer groups with `XREADGROUP` and `XACK` to ensure
    at-least-once delivery.
-   Create the group on startup with `XGROUP CREATE` if it doesn't
    exist.
-   Producers append jobs via `XADD` so workers can recover pending
    entries after restarts.
-   Monitor `XPENDING` for stuck messages and reclaim them with `XCLAIM`
    when necessary.

# # llama.cpp build

-   Compile via `scripts/setup_llama_cpp.sh --arch $(go env GOARCH)`.
-   Source `local_env/llama_env.sh` so Go picks up the correct CGO
    flags.
-   Keep per-arch builds under
    `third_party/llama.cpp/build/<arch>/install/lib/`.

# # Config variables

-   Define paths like `SMALL_MODEL_PATH` and tools such as `FFMPEG_PATH`
    via environment variables.
-   Tests can override these values via Viper or `config.LoadEnv()`.

# # Related work

Other projects such as OpenDevin or LMDeploy favour HTTP queues and
Python wrappers. Fluxibri opts for go-redis, gRPC and pkg-config
bindings to keep latency low.

*Takeaway: tune your Redis client, persist the database and export build
flags to keep the stack stable.*
