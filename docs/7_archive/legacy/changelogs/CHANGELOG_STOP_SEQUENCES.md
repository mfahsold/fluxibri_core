# # Stop Sequences Implementation - Changelog Entry

**Add this to CHANGELOG.md under \## \[Unreleased\] section:**

-   **Fix: Stop Sequences Implementation (CRITICAL FIX) 🔴** - Fixed
    endless `<end_of_turn>` token repetition bug that caused models to
    generate hundreds of stop tokens instead of terminating cleanly.
    **Root Cause**: Worker binaries were built without CGO support,
    causing them to use `llama_stub.go` instead of `llama_native.go`.
    The stub always fails with "llama backend requires cgo" on startup.
    **Three-Part Solution**: (1) **Environment Configuration**: Added
    `STREAM_STOP_SEQUENCES` to all worker services in
    `deploy/compose/docker-compose.yml` (worker_small, worker_micro,
    worker_big) with default value `<end_of_turn>` for Gemma models.
    Supports multiple sequences (comma/semicolon/newline separated). (2)
    **Stop Sequence Detection**: Implemented string-based matching in
    `pkg/llm_service/llama_native.go` that accumulates generated text
    and checks `strings.Contains()` before emitting tokens. This
    correctly handles multi-token sequences like `<end_of_turn>` which
    may tokenize across multiple token IDs. Stops immediately when any
    configured sequence appears, without emitting the stop sequence
    itself. (3) **Build Process**: Documented that proper CGO support
    requires using
    `./scripts/quickstart.sh --force-build --prebuild-all` (canonical
    build path) instead of manual `docker build` or `go build` commands.
    Without CGO, Go's build tags cause `llama_stub.go` to be used
    instead of `llama_native.go`. **Configuration Flow**:
    `STREAM_STOP_SEQUENCES` env var → `cfgpkg.StreamStopSequences()`
    loads and parses → `simpleworker` passes via
    `GenerateOptions.StopSequences` → `llama_native.Generate()` checks
    during generation loop → breaks before emitting stop token.
    **Impact**: Models now terminate cleanly after first `<end_of_turn>`
    token instead of generating endless repetitions. Latency reduced
    from timeout/manual stop to proper termination. Works across all
    Gemma model variants. **Validation**: With properly built binaries
    (CGO enabled), test query
    `./fluxibri ask "Was ist Machine Learning?"` produces clean single
    response ending with exactly one `<end_of_turn>` token.
    **Documentation**: Created comprehensive guide at
    `docs/technical/concepts/Stop_Sequences.md` covering configuration,
    implementation details, troubleshooting, and build requirements.
    (pkg/llm_service/llama_native.go lines 198-236: stop sequence
    checking logic; pkg/llm_service/service.go: added
    `StopSequences []string` field to `GenerateOptions`;
    pkg/simpleworker/simpleworker.go lines 372-378: passes
    `cfg.stopSeqs` to `GenerateOptions`;
    deploy/compose/docker-compose.yml lines 86, 109, 190: added
    `STREAM_STOP_SEQUENCES` to worker environments;
    docs/technical/concepts/Stop_Sequences.md: complete implementation
    guide) (Refs AGENTS.md)
