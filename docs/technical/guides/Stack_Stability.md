---
title: Stack Stability Guide
summary: Hardening Redis usage and llama.cpp integration.
updated: 2027-05-05
---

*A nimble hummingbird steadies each wingbeat for a smoother flight.*

## Redis connections

- Increase `PoolSize` and `PoolTimeout` when using go-redis under load.
- Set `MinIdleConns` so a few connections stay ready for bursts.
- Example:

```go
rdb := redis.NewClient(&redis.Options{
    Addr: "localhost:6379",
    PoolSize: 50,
    PoolTimeout: 2 * time.Second,
    MinIdleConns: 10,
})
```
- Set `GOMAXPROCS` appropriately so the default pool (10× `GOMAXPROCS`) doesn't starve under heavy concurrency.
- Close `PubSub` or temporary connections once finished so they return to the pool.
- Watch for blocking commands via `SLOWLOG` and release idle connections.
- Set gRPC keepalive parameters and context timeouts so stalled calls fail fast.
  
```go
conn, err := grpc.DialContext(ctx, addr,
    grpc.WithTransportCredentials(creds),
    grpc.WithKeepaliveParams(keepalive.ClientParameters{
        Time:    5 * time.Minute,
        Timeout: 20 * time.Second,
    }))
```

## Redis containers

- Prefer the official `redis/redis-stack-server` image.
- Mount a configuration file and persist `/data` with the `redis_data` volume.
- Enable `requirepass` or ACLs when binding to `0.0.0.0`.
- Configure a `HEALTHCHECK` in Docker so services start only after Redis reports `healthy`.

## Streams for workers

- Use consumer groups with `XREADGROUP` and `XACK` to ensure at-least-once delivery.
- Monitor `XPENDING` for stuck messages and reclaim them with `XCLAIM` when necessary.
- From Redis 7 onwards `XAUTOCLAIM` can simplify reclaiming old entries.

## llama.cpp build

- Compile via `scripts/setup_llama_cpp.sh --arch $(go env GOARCH)`.
- Source `local_env/llama_env.sh` so Go picks up the correct CGO flags.
- Keep per-arch builds under `third_party/llama.cpp/build/<arch>/`.
- When GPUs are available run `setup_llama_cpp.sh --gpu cuda` to build with cuBLAS support.

## Config variables

- Define paths like `SMALL_MODEL_PATH` and tools such as `FFMPEG_PATH` via environment variables.
- Tests can override these values via Viper or `config.LoadEnv()`.

## Related work

Other projects such as OpenDevin or LMDeploy favour HTTP queues and Python wrappers. Fluxibri opts for go-redis, gRPC and pkg-config bindings to keep latency low.

*Takeaway: tune your Redis client, persist the database and export build flags to keep the stack stable.*
