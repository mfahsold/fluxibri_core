---
title: Go 1.25 Feature Review
summary: Candidate improvements and backlog items for the upcoming release
updated: 2025-06-29
---

# Go 1.25 Feature Review

*A nimble hummingbird eyes the approaching upgrade.*

Go 1.25 is due in August 2025. These notes highlight features that could help Fluxibri and outline preparation steps.

## Highlights

- **Container-aware `GOMAXPROCS`** adjusts the default CPU limit based on cgroup bandwidth. This prevents runaway threads in pods. Benchmark against our manual settings.
- **Experimental `greenteagc` garbage collector** promises 10–40% lower GC overhead. Test with `GOEXPERIMENT=greenteagc` on Pi and x86 nodes.
- **`encoding/json/v2`** offers faster decoding and extra options. Compare with our current `goccy/go-json` usage.
- **New `go vet` analyzers** (`waitgroup` and `hostport`) catch common mistakes. Enable them in CI.
- **`testing/synctest`** lets us run concurrent tests with a fake clock. Useful for worker batching.
- **`runtime/trace` FlightRecorder** can snapshot the last seconds of execution for debugging stalls.
- **`net/http.CrossOriginProtection`** rejects suspicious cross-origin requests without tokens.
- **`go doc -http`** serves documentation directly. Mention in the Contributor Guide.
- **`go.mod` `ignore` directive** excludes unnecessary folders from the build.

## Backlog Items

1. **BENCH-01** – Benchmark container-aware `GOMAXPROCS` versus manual config.
2. **BENCH-02** – Measure `greenteagc` impact on memory and latency.
3. **API-14** – Evaluate `encoding/json/v2` and decide whether to switch or keep `go-json`.
4. **CI-08** – Enable new `go vet` analyzers in pre-commit.
5. **TEST-22** – Prototype `testing/synctest` in worker batcher tests.
6. **DEV-07** – Add optional FlightRecorder support controlled by build tags.
7. **NET-10** – Assess `CrossOriginProtection` in the API server.
8. **DOC-15** – Document `go doc -http` as a helper for local API docs.
9. **INFRA-05** – Use the new `ignore` directive to skip `third_party/go-llama.cpp/examples`.

### Risks and Dependencies

- Experimental features may change before final release. Keep them behind tags until stable.
- Container-aware `GOMAXPROCS` might interfere with our energy scheduler. Verify with long runs.
- `CrossOriginProtection` may clash with existing CORS headers. Test thoroughly with the web UI.
- Go 1.25 drops older macOS support. Ensure all dev machines run macOS 12 or later.

**Takeaway:** Careful evaluation will let Fluxibri glide into Go 1.25 with sharper wings and smoother performance.

