---
title: "Phase 1 Tomorrow Tasks (Archive)"
summary: Archived daily task list captured during Phase 1 execution.
updated: 2025-10-30
---

# Archived Note

> Archived on 2025-10-28 as part of documentation consolidation. This
> checklist remains for historical context only.

# Tomorrow's Tasks - Oct 25, 2025

# # Status: 🟡 READY FOR TOMORROW

**What's Done**: API types + HTTP skeleton compiling ✅ **What's
Needed**: Config + Docker + Tests for Checkpoint 1 **Timeline**: Full
day (09:00-17:00 UTC)

------------------------------------------------------------------------

# # Task 1.4 - Configuration System (2-3 hours)

# ## Objective

Integrate Viper configuration so the HTTP server can read settings from
`.env` and environment variables.

# ## Deliverables

-   [ ] Add HTTP_PORT and ORCHESTRATOR_GRPC_ADDR to .env
-   [ ] Update cmd/orchestrator/main.go to launch HTTP server alongside
    gRPC
-   [ ] Call config.RegisterDefaults() on startup
-   [ ] Test that config reads from .env and env vars

# ## Files to Modify/Create

-   `pkg/config/v2_defaults.go` ✅ **Already created**
-   `.env` - Add HTTP_PORT=8080, ORCHESTRATOR_GRPC_ADDR=localhost:9000
-   `cmd/orchestrator/main.go` - Add HTTP server launch

# ## Quick Implementation Path

``` go
// In cmd/orchestrator/main.go main()
config.RegisterDefaults()
if err := config.Validate(); err != nil {
    return fmt.Errorf("config validation failed: %w", err)
}

// Launch HTTP server in goroutine
httpSrv, err := httpapi.NewServer(ctx, config.HTTPPort(), config.OrchestratorAddr())
if err != nil {
    return fmt.Errorf("failed to create HTTP server: %w", err)
}

go func() {
    if err := httpSrv.Start(ctx); err != nil {
        logger.Fatalf("HTTP server error: %v", err)
    }
}()
```

# ## Success Criteria

-   [ ] HTTP server starts without errors
-   [ ] Config loads from .env
-   [ ] Environment variables override .env
-   [ ] Orchestrator gRPC address is configurable

------------------------------------------------------------------------

# # Task 1.5 - Docker MVP (2-3 hours)

# ## Objective

Create a simple docker-compose.yml that runs the full stack locally.

# ## Deliverables

-   [ ] `deploy/v2/docker-compose.yml` with orchestrator + HTTP server
-   [ ] Optional: ollama or Ollama worker for testing
-   [ ] Test: `docker-compose up` works
-   [ ] Test: `curl http://localhost:8080/health` returns ok

# ## File to Create

`deploy/v2/docker-compose.yml`

# ## Minimal Template

``` yaml
version: '3.8'

services:
# Existing orchestrator gRPC service
  orchestrator:
    image: fluxibri-orchestrator:latest
    ports:
      - "9000:9000"
    environment:
      - LOG_LEVEL=debug

# HTTP API layer (v2.0 new)
# Note: Both in same binary for now, launched via cmd/orchestrator/main.go

# Optional workers for testing
# Could add ollama:8080 or ollama:11434 here
```

# ## Success Criteria

-   [ ] docker-compose.yml created in deploy/v2/
-   [ ] HTTP server accessible on :8080
-   [ ] Orchestrator accessible on :9000
-   [ ] Basic health check works: `curl http://localhost:8080/health`

------------------------------------------------------------------------

# # Task 1.6 - Tests & Validation (2-3 hours)

# ## Objective

Write unit tests and perform manual validation to reach Checkpoint 1.

# ## Deliverables

-   [ ] `TestChatCompletions()` - POST /v1/chat/completions
-   [ ] `TestListModels()` - GET /v1/models
-   [ ] `TestHealth()` - GET /health
-   [ ] Manual curl tests for each endpoint
-   [ ] Zero lint errors: `go build ./pkg/api/...`

# ## Test Template

``` go
// In pkg/api/httpapi_test.go
func TestChatCompletions(t *testing.T) {
    // 1. Create mock orchestrator (optional, can skip for now)
    // 2. Start HTTP server
    // 3. POST to /v1/chat/completions
    // 4. Verify response format
}

func TestListModels(t *testing.T) {
    // Similar pattern
}

func TestHealth(t *testing.T) {
    // Test health endpoint
}
```

# ## Manual Tests

``` bash
# Start server locally
go run ./cmd/orchestrator/main.go

# In another terminal
# Test health
curl http://localhost:8080/health

# Test models
curl http://localhost:8080/v1/models

# Test chat (may fail without orchestrator, but should parse cleanly)
curl -X POST http://localhost:8080/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{"model":"llama2","messages":[{"role":"user","content":"hello"}]}'
```

# ## Success Criteria

-   [ ] All handler tests written
-   [ ] No lint errors
-   [ ] curl tests validate JSON formatting
-   [ ] Code compiles: `go build ./cmd/orchestrator`

------------------------------------------------------------------------

# # CHECKPOINT 1 Validation (17:00 UTC Friday)

# ## Requirements for Passing

-   ✅ HTTP server running on :8080
-   ✅ GET /health returns {"status":"ok"}
-   ✅ 0 Go build errors
-   ✅ docker-compose works (or at least config is valid)
-   ✅ Git shows daily progress (commits for 1.4, 1.5, 1.6)

# ## How to Validate

``` bash
# 1. Build
go build ./cmd/orchestrator/

# 2. Run
./orchestrator &

# 3. Test
curl http://localhost:8080/health

# Expected:
# {"status":"ok","timestamp":..,"version":"2.0.0",...}

# 4. Check git
git log --oneline | head -5
```

------------------------------------------------------------------------

# # Time Allocation (6 hour day)

  Task         Time       Status
  ------------ ---------- -----------------
  1.4 Config   2.5h       ⏭️ Next
  1.5 Docker   2.0h       ⏭️ After 1.4
  1.6 Tests    1.5h       ⏭️ After 1.5
  Validation   1.0h       ⏭️ Before 17:00
  **Total**    **7.0h**   

------------------------------------------------------------------------

# # Files Ready to Use

  File                             Status    Note
  -------------------------------- --------- ------------------------
  `pkg/api/v1/types.go`            ✅ Done   OpenAI types
  `pkg/api/http.go`                ✅ Done   HTTP handlers
  `pkg/config/v2_defaults.go`      ✅ Done   Viper defaults
  `pkg/api/httpapi_test.go`        ✅ Done   Test template
  `cmd/orchestrator/main.go`       🔴 TODO   Add HTTP server launch
  `deploy/v2/docker-compose.yml`   🔴 TODO   Create
  `.env`                           🔴 TODO   Add HTTP settings

------------------------------------------------------------------------

# # Dependency Chain

    1.4 Configuration
      └─ Depends on: Nothing (can start immediately)
         Enables: 1.5, 1.6

    1.5 Docker
      └─ Depends on: 1.4 (needs config)
         Enables: Full stack testing

    1.6 Tests
      └─ Depends on: 1.4, 1.5 (can work independently)
         Final validation

------------------------------------------------------------------------

# # How to Run Tomorrow

# ## Morning (Start at 09:00)

``` bash
# Pull latest code
git pull

# Task 1.4: Update config
cd pkg/config
# See if v2_defaults.go loads

# Modify cmd/orchestrator/main.go to integrate HTTP server
```

# ## Midday (Task 1.5)

``` bash
# Create docker-compose
mkdir -p deploy/v2
cat > deploy/v2/docker-compose.yml << 'EOF'
# ... docker-compose content ...
EOF

# Build: docker-compose build
# Test: docker-compose up
```

# ## Afternoon (Task 1.6)

``` bash
# Write tests in pkg/api/httpapi_test.go
# Run: go test ./pkg/api/...
# Manual curl tests
```

# ## Before 17:00 UTC

``` bash
# Validate all success criteria
go build ./cmd/orchestrator/
# Start server and test endpoints
# Push to git with clear commit messages
```

------------------------------------------------------------------------

# # Success Message

When all 3 tasks are complete, you'll be able to:

✅ Configure HTTP server via .env ✅ Launch full stack with
docker-compose ✅ Test endpoints with curl ✅ Pass Checkpoint 1
validation

Then → **Phase 1 Kickoff Monday** 🚀

------------------------------------------------------------------------

# # Quick Reference Links

-   OpenAI API Spec: https://platform.openai.com/docs/api-reference
-   Viper Docs: https://github.com/spf13/viper#getting-started
-   docker-compose Spec: https://docs.docker.com/compose/compose-file/

------------------------------------------------------------------------

**Status**: 🟢 Ready to start tomorrow! **Estimated Completion**: Friday
17:30 UTC (on time) **Checkpoint 1**: Friday 17:00 UTC ✅
