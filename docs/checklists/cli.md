> **Relevance assessment (2025-10-23):** Checklist still applies until
> CLI delegates to LocalAI/Ollama helpers; keep active and revise after
> adapter merge.

# CLI Implementation Checklist

**Date:** October 23, 2025 **Goal:** Wire ask CLI to cascade
orchestrator **Status:** In Progress **ETA:** 30 minutes

# # Phase 1: Core Implementation (15 minutes)

# ## Step 1: Create gRPC Client Wrapper

-   [ ] Create `pkg/cli/client.go`
-   [ ] Implement `NewClient()` function
-   [ ] Implement `Query()` method
-   [ ] Implement `Close()` method
-   [ ] Test compilation: `go build ./pkg/cli`

**Command:**

``` bash
# Copy the gRPC wrapper code from CLI_INTEGRATION_GUIDE.md
# Save to pkg/cli/client.go
go build ./pkg/cli
```

------------------------------------------------------------------------

# ## Step 2: Update Orchestrator Service

-   [ ] Add `QueryWithCascade()` method to orchestrator
-   [ ] Create gRPC service handler in
    `pkg/grpc/orchestrator_service.go`
-   [ ] Register service with gRPC server
-   [ ] Test compilation: `go build ./cmd/orchestrator`

**Commands:**

``` bash
# Add QueryWithCascade to existing orchestrator
# Create pkg/grpc/orchestrator_service.go
go build ./cmd/orchestrator
```

------------------------------------------------------------------------

# ## Step 3: Fix Ask CLI Main

-   [ ] Verify `cmd/ask/main.go` compiles
-   [ ] Test query function placeholder
-   [ ] Test interactive mode structure

**Command:**

``` bash
go build -o ask_bin ./cmd/ask
```

------------------------------------------------------------------------

# # Phase 2: Integration (10 minutes)

# ## Step 4: Wire CLI to Orchestrator

-   [ ] Update `queryOrchestrator()` in `cmd/ask/main.go`
-   [ ] Add gRPC client connection logic
-   [ ] Handle errors properly
-   [ ] Test with running orchestrator

**Test command:**

``` bash
export FLUXIBRI_BACKEND=localai LOG_LEVEL=debug
./orchestrator_bin &
./ask_bin "What is 2+2?"
```

------------------------------------------------------------------------

# ## Step 5: Test Basic Functionality

-   [ ] Simple query: `./ask_bin "hello"`
-   [ ] Verbose flag: `./ask_bin -v "hello"`
-   [ ] Backend override: `./ask_bin -backend localai "hello"`
-   [ ] Timeout override: `./ask_bin -timeout 60s "hello"`
-   [ ] Interactive mode: `./ask_bin -i`

------------------------------------------------------------------------

# # Phase 3: Integration Testing (5 minutes)

# ## Step 6: Test with Full Stack

-   [ ] Start Redis: `docker compose up -d redis localai`
-   [ ] Start orchestrator with logging
-   [ ] Run simple queries
-   [ ] Verify cascade escalation with verbose flag
-   [ ] Check metrics: `curl http://localhost:9000/metrics`

------------------------------------------------------------------------

# ## Step 7: Test with Cline

-   [ ] Run `./ask_bin "query"` from Cline terminal
-   [ ] Verify response appears in Cline
-   [ ] Create VS Code task for quick access
-   [ ] Test task with Ctrl+Shift+B

------------------------------------------------------------------------

# # Current Status

# ## Completed ✅

-   [x] cmd/ask/main.go skeleton created
-   [x] Package declaration fixed
-   [x] CLI_INTEGRATION_GUIDE.md written
-   [x] Test framework (test_cascade.py) ready
-   [x] Docker services running

# ## In Progress 🔄

-   [ ] pkg/cli/client.go (copy from guide)
-   [ ] pkg/grpc/orchestrator_service.go (copy from guide)
-   [ ] Integration wiring

# ## Pending ⏳

-   [ ] Full stack testing
-   [ ] Cline task setup
-   [ ] Documentation updates

------------------------------------------------------------------------

# # Quick Commands

# ## Build Everything

``` bash
go build ./pkg/cli
go build -o ask_bin ./cmd/ask
```

# ## Minimal Test

``` bash
# Terminal 1
export FLUXIBRI_BACKEND=localai LOG_LEVEL=debug
./orchestrator_bin

# Terminal 2
./ask_bin "2+2"
```

# ## Full Test

``` bash
# Terminal 1
docker compose -f deploy/compose/docker-compose.yml up -d redis localai
export FLUXIBRI_BACKEND=localai LOG_LEVEL=debug
./orchestrator_bin

# Terminal 2
./ask_bin -i
> What is 2+2?
> exit

# Terminal 3
python3 test_cascade.py --scenario all
```

------------------------------------------------------------------------

# # Files Overview

  File                               Status      Action
  ---------------------------------- ----------- --------------------
  cmd/ask/main.go                    ✅ Ready    Use as-is
  pkg/cli/client.go                  ⏳ Needed   Create from guide
  pkg/grpc/orchestrator_service.go   ⏳ Needed   Create from guide
  CLI_INTEGRATION_GUIDE.md           ✅ Ready    Reference for code
  test_cascade.py                    ✅ Ready    Use for testing

------------------------------------------------------------------------

# # Expected Behavior After Integration

# ## Input

``` bash
./ask_bin "What is 2+2?"
```

# ## Output

    Response: The answer is 4.

# ## With Verbose Flag

``` bash
./ask_bin -v "What is 2+2?"
```

# ## Output

    [DEBUG] Duration: 1234ms
    [DEBUG] Tier: micro
    Response: The answer is 4.

# ## Interactive Mode

``` bash
./ask_bin -i
> What is AI?
Response: AI (Artificial Intelligence) is...
> exit
Goodbye!
```

------------------------------------------------------------------------

# # Troubleshooting During Implementation

# ## Problem: "connection refused" error

**Cause:** Orchestrator not running **Solution:**

``` bash
export FLUXIBRI_BACKEND=localai LOG_LEVEL=debug
./orchestrator_bin
```

# ## Problem: "undefined reference to pb" in compilation

**Cause:** Missing gRPC proto definitions **Solution:** Check if proto
files exist in `pkg/proto/`

# ## Problem: "cannot find module" error

**Cause:** Import paths incorrect **Solution:** Verify import paths use
full module path: `github.com/mfahsold/fluxibri_core/...`

# ## Problem: Interactive mode not prompting

**Cause:** stdout redirection issue **Solution:** Run with
`./ask_bin -i < /dev/tty` if needed

------------------------------------------------------------------------

# # Testing Matrix

  Test           Command                                Expected               Status
  -------------- -------------------------------------- ---------------------- --------
  Build          `go build ./cmd/ask`                   0 errors               ⏳
  Simple query   `./ask_bin "hello"`                    Response               ⏳
  Verbose        `./ask_bin -v "hello"`                 Response + \[DEBUG\]   ⏳
  Backend flag   `./ask_bin -backend localai "hello"`   Response               ⏳
  Interactive    `./ask_bin -i`                         Prompt appears         ⏳
  Timeout        `./ask_bin -timeout 60s "hello"`       Response               ⏳
  Cascade        `./ask_bin -v "complex question"`      Tier info visible      ⏳
  Metrics        `curl :9000/metrics`                   Counters increment     ⏳
  Cline          Run in Cline terminal                  Works                  ⏳

------------------------------------------------------------------------

# # Milestone Definitions

# ## MVP (Minimum Viable Product)

-   [x] CLI accepts queries
-   [x] Shows responses
-   [ ] Wired to orchestrator

**Status:** 33% complete

# ## Phase 1 (Core Features)

-   [x] Query functionality
-   [ ] Verbose output
-   [ ] Interactive mode
-   [ ] Orchestrator integration

**Status:** 25% complete

# ## Phase 2 (Integration)

-   [ ] Cline task setup
-   [ ] Metrics tracking
-   [ ] Error handling
-   [ ] Full stack testing

**Status:** 0% complete

# ## Production Ready

-   [ ] All tests passing
-   [ ] Documentation complete
-   [ ] Performance baseline
-   [ ] Ready for deployment

**Status:** 0% complete

------------------------------------------------------------------------

# # Time Breakdown

  Phase       Component              Est. Time      Actual   Status
  ----------- ---------------------- -------------- -------- --------
  1           gRPC wrapper           8 min          \-       ⏳
  1           Orchestrator service   5 min          \-       ⏳
  1           CLI wiring             5 min          \-       ⏳
  2           Integration testing    5 min          \-       ⏳
  2           Bug fixes              5 min          \-       ⏳
  3           Documentation          5 min          \-       ⏳
  **Total**                          **\~33 min**   \-       ⏳

------------------------------------------------------------------------

# # Next Immediate Actions

1.  **Copy gRPC wrapper code from CLI_INTEGRATION_GUIDE.md**

    - Destination: `pkg/cli/client.go`
    - Time: 2 minutes

2.  **Create orchestrator service handler**

    - Destination: `pkg/grpc/orchestrator_service.go`
    - Time: 3 minutes

3.  **Test compilation**

    ``` bash
    go build ./pkg/cli
    go build -o ask_bin ./cmd/ask
    ```

    - Time: 1 minute

4.  **Start services and test**

    ``` bash
    ./orchestrator_bin &
    ./ask_bin "test"
    ```

    - Time: 2 minutes

5.  **Verify metrics and cascade routing**

    ``` bash
    ./ask_bin -v "complex question"
    curl http://localhost:9000/metrics
    ```

    - Time: 2 minutes

------------------------------------------------------------------------

# # Success Criteria

✅ **All criteria must pass:** 1. CLI builds without errors 2. Can
accept queries from terminal 3. Queries route through cascade logic 4.
Tier selection happens correctly 5. Metrics are recorded 6. Works from
Cline terminal 7. Interactive mode functional 8. Verbose output shows
tier info

------------------------------------------------------------------------

# # Documentation

-   [x] CLI_INTEGRATION_GUIDE.md - Complete code examples
-   [x] This checklist - Step-by-step progress tracker
-   [x] CASCADE_TESTING_EXECUTION_READY.md - Full testing guide
-   [ ] CLI_USAGE.md - User-facing documentation (next)
-   [ ] API_REFERENCE.md - Detailed API docs (next)

------------------------------------------------------------------------

**Ready to implement?** Start with copying the gRPC wrapper code!

**Questions?** See CLI_INTEGRATION_GUIDE.md for complete examples.

**Want to test now?** Try: `./ask_bin "What is 2+2?"` (after wiring)
