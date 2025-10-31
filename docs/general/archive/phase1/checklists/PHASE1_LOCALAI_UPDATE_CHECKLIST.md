---
title: "Phase 1 LocalAI Update Checklist"
summary: Checklist for updating ollama to v3.1.0 during Phase 1.
updated: 2025-10-30
---

# Phase 1: ollama v3.1.0 Update - Quick Start

**Duration**: \~1 hour (mostly waiting for Docker operations) **Risk
Level**: LOW ✅ (backward compatible) **Rollback Time**: 2 minutes

------------------------------------------------------------------------

# # Pre-Flight Check (5 min)

``` bash
# 1. Verify current ollama version
docker inspect ollama/ollama:v3.0.0 --format='{{.Config.Image}}'
# Expected: ollama/ollama:v3.0.0

# 2. Check all services running
docker compose -f deploy/compose/docker-compose.yml ps | grep -E "ollama|orchestrator|api_server"

# 3. Quick API test (current version)
curl -s http://localhost:8080/v1/models | jq '.data | length'
```

------------------------------------------------------------------------

# # Step 1: Pull New Version (5 min)

``` bash
# Pull latest ollama image
docker pull ollama/ollama:latest

# Check what version we got
docker run --rm ollama/ollama:latest --version
# Expected output: Something like "v3.1.0" or later

# Alternative: Use specific version if you know it
docker pull ollama/ollama:v3.1.0
```

**⚠️ If you want a SPECIFIC version:**

``` bash
# Check available versions
curl -s 'https://registry.hub.docker.com/v2/repositories/ollama/ollama/tags/?page_size=50' | jq '.results[] | .name' | head -20
# Or visit: https://hub.docker.com/r/ollama/ollama/tags
```

------------------------------------------------------------------------

# # Step 2: Create Test Branch (2 min)

``` bash
# Create isolated test branch
git checkout -b feature/ollama-v3.1.0-upgrade

# Verify branch
git branch --show-current
# Expected: feature/ollama-v3.1.0-upgrade
```

------------------------------------------------------------------------

# # Step 3: Update docker-compose.yml (1 min)

**File**: `deploy/compose/docker-compose.yml` **Line**: 251

# ## Before

``` yaml
ollama:
  <<: *fluxibri-service
  image: "${ollama_IMAGE:-ollama/ollama:v3.0.0}"
```

# ## After

``` yaml
ollama:
  <<: *fluxibri-service
  image: "${ollama_IMAGE:-ollama/ollama:v3.1.0}"
```

# ## Using Command Line

``` bash
# Update the file
sed -i 's|ollama:v3\.0\.0|ollama:v3.1.0|g' deploy/compose/docker-compose.yml

# Verify change
grep "ollama_IMAGE" deploy/compose/docker-compose.yml
# Expected: image: "${ollama_IMAGE:-ollama/ollama:v3.1.0}"
```

------------------------------------------------------------------------

# # Step 4: Stop Current Stack (2 min)

``` bash
# Stop all services
docker compose -f deploy/compose/docker-compose.yml down

# Wait for clean shutdown
sleep 5

# Verify nothing running
docker ps | grep ollama
# Expected: (empty - no results)
```

------------------------------------------------------------------------

# # Step 5: Start Stack with New Version (5 min)

``` bash
# Start stack
docker compose -f deploy/compose/docker-compose.yml up -d

# Wait for services to start
sleep 30

# Verify all services running
docker compose -f deploy/compose/docker-compose.yml ps

# Expected: All 8 services running (api_server, orchestrator, ollama, ollama, redis, etc.)
```

------------------------------------------------------------------------

# # Step 6: Smoke Tests (10 min)

# ## Test 1: ollama Direct Endpoint

``` bash
# Get available models
curl -s http://localhost:8080/v1/models | jq '.data[0]'
# Expected: Model info like gpt-3.5-turbo

# Quick test query
curl -s -X POST http://localhost:8080/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{
    "model": "gpt-3.5-turbo",
    "messages": [{"role": "user", "content": "What is 2+2?"}],
    "max_tokens": 50
  }' | jq '.choices[0].message.content'

# Expected: "4" or similar
```

# ## Test 2: Via Fluxibri API Server

``` bash
# Test through the API wrapper
curl -s -X POST http://localhost:8100/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{
    "model": "gpt-3.5-turbo",
    "messages": [{"role": "user", "content": "Hello ollama!"}],
    "max_tokens": 50
  }' | jq '.choices[0].message.content'

# Expected: Some response from ollama
```

# ## Test 3: Orchestrator HTTP Backend Registration

``` bash
# Check logs for successful registration
docker compose -f deploy/compose/docker-compose.yml logs orchestrator | grep -i "registered\|http-ollama"

# Expected: "Registered ollama as virtual worker: name=http-ollama-big, tier=big"
```

# ## Test 4: Streaming (Optional)

``` bash
# Test streaming endpoint
curl -s -X POST http://localhost:8080/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{
    "model": "gpt-3.5-turbo",
    "messages": [{"role": "user", "content": "Count to 3"}],
    "stream": true
  }'

# Expected: Streaming output (data: {...}, data: {...}, etc.)
```

------------------------------------------------------------------------

# # Step 7: Error Check (5 min)

``` bash
# Check for any errors in ollama logs
docker compose -f deploy/compose/docker-compose.yml logs ollama | grep -i error

# Expected: (empty or only minor warnings)

# Check Orchestrator for issues
docker compose -f deploy/compose/docker-compose.yml logs orchestrator | grep -i error

# Expected: (empty)

# Check API Server
docker compose -f deploy/compose/docker-compose.yml logs api_server | tail -20

# Expected: Healthy service logs, no connection errors
```

------------------------------------------------------------------------

# # Step 8: Performance Check (5 min) - Optional

``` bash
# Measure latency (time this command)
time curl -s -X POST http://localhost:8080/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{
    "model": "gpt-3.5-turbo",
    "messages": [{"role": "user", "content": "test"}]
  }' > /dev/null

# Expected: 2-5 seconds for CPU-only
# If significantly slower (>10s), something might be wrong

# Check memory usage
docker stats ollama --no-stream | tail -1

# Expected: 2-4 GB memory for Mistral 7B
# If > 6GB, might need context size adjustment
```

------------------------------------------------------------------------

# # Step 9: Commit Changes (5 min)

``` bash
# Check what changed
git diff deploy/compose/docker-compose.yml

# Add changes
git add deploy/compose/docker-compose.yml

# Commit
git commit -m "chore(ollama): upgrade from v3.0.0 to v3.1.0

- Updated docker-compose.yml
- Verified HTTP backend adapter compatibility
- All smoke tests passing
- Performance acceptable"

# Verify commit
git log --oneline | head -1
```

------------------------------------------------------------------------

# # Step 10: Create Pull Request (5 min)

``` bash
# Push branch
git push origin feature/ollama-v3.1.0-upgrade

# View branch on GitHub
echo "Push this URL to GitHub: https://github.com/mfahsold/fluxibri_core/pull/new/feature/ollama-v3.1.0-upgrade"
```

# ## PR Description Template

``` markdown
# # ollama Update: v3.0.0 → v3.1.0

# ## Changes
- Updated ollama image version in docker-compose.yml
- Verified all endpoints work correctly
- No API breaking changes detected

# ## Testing
- ✅ Direct API endpoints tested (`/v1/models`, `/v1/chat/completions`)
- ✅ Fluxibri cascade routing works with new version
- ✅ HTTP backend adapter registration verified
- ✅ Streaming responses working
- ✅ Memory/performance acceptable

# ## Checklist
- [x] docker-compose.yml updated
- [x] Tests pass
- [x] No breaking API changes
- [x] Logs reviewed for errors
- [x] Performance verified
```

------------------------------------------------------------------------

# # Step 11: Code Review & Merge (Variable)

**Things Reviewers Should Check:** - ✅ Version correctly updated
(v3.0.0 → v3.1.0) - ✅ No other files modified - ✅ Smoke test results
in PR comments - ✅ No breaking API changes mentioned

**After Approval:**

``` bash
# Merge PR (via GitHub or CLI)
git checkout main
git pull origin main
git merge feature/ollama-v3.1.0-upgrade
git push origin main
```

------------------------------------------------------------------------

# # Step 12: Verify Production (5 min)

**After merged to main:**

``` bash
# Pull latest main
git checkout main
git pull origin main

# Restart stack
docker compose -f deploy/compose/docker-compose.yml down
sleep 5
docker compose -f deploy/compose/docker-compose.yml up -d
sleep 30

# Final verification
curl -s http://localhost:8080/v1/models | jq '.data | length'
./fluxibri ask "Production test with new ollama"

# Expected: Chat response, all services healthy
```

------------------------------------------------------------------------

# # Rollback Procedure (If Issues - 2 min)

``` bash
# If something goes wrong, rollback is simple:

# Option 1: Undo the commit
git revert HEAD
git push origin main

# Option 2: Restore previous version manually
sed -i 's|ollama:v3\.1\.0|ollama:v3.0.0|g' deploy/compose/docker-compose.yml
docker compose -f deploy/compose/docker-compose.yml down
docker compose -f deploy/compose/docker-compose.yml up -d

# Verify old version running
curl -s http://localhost:8080/v1/models
```

------------------------------------------------------------------------

# # Checklist ✅

-   [ ] Pre-flight checks passed (current version verified)
-   [ ] New version pulled (`docker pull ollama/ollama:v3.1.0`)
-   [ ] Test branch created (`feature/ollama-v3.1.0-upgrade`)
-   [ ] docker-compose.yml updated (line 251)
-   [ ] Stack stopped cleanly
-   [ ] Stack started with new version
-   [ ] Smoke test 1 passed (direct `/v1/models`)
-   [ ] Smoke test 2 passed (via API server)
-   [ ] Smoke test 3 passed (orchestrator registration)
-   [ ] Error logs reviewed (no issues)
-   [ ] Performance acceptable (latency reasonable)
-   [ ] Changes committed
-   [ ] PR created
-   [ ] PR reviewed and approved
-   [ ] Changes merged to main
-   [ ] Production verification passed

------------------------------------------------------------------------

# # Troubleshooting

# ## ollama Container Won't Start

``` bash
# Check logs
docker compose logs ollama | tail -50

# Common fixes:
# 1. Model cache permission issue
chmod 777 ~/fluxibri-models

# 2. Port already in use
lsof -i :8080  # Kill any process on 8080

# 3. Docker image corrupted
docker pull ollama/ollama:v3.1.0 --no-cache
```

# ## Models Not Loading

``` bash
# Check model directory
ls -la ~/fluxibri-models/

# Verify mounted correctly in container
docker inspect compose-ollama-1 | grep -A 5 Mounts

# Restart ollama
docker compose restart ollama
sleep 20
curl http://localhost:8080/v1/models
```

# ## API Endpoint Not Responding

``` bash
# Check if container running
docker ps | grep ollama

# Check health
docker inspect compose-ollama-1 --format='{{.State.Health}}'

# Try health endpoint directly
curl http://localhost:8080/readiness
curl http://localhost:8080/liveness

# Check orchestrator can reach it
docker compose exec orchestrator curl -v http://ollama:8080/v1/models
```

# ## Performance Degradation

``` bash
# Check resource usage
docker stats ollama

# Check context size setting
docker compose logs ollama | grep -i context

# If memory high, reduce context size in docker-compose.yml:
ollama_CONTEXT_SIZE: 2048  # Reduce from 4096
```

------------------------------------------------------------------------

# # Success Criteria

  Criterion                    Expected                        Status
  ---------------------------- ------------------------------- --------
  ollama version updated      v3.1.0                          ✅
  Stack starts cleanly         All 8 services                  ✅
  Models load                  `GET /v1/models` returns list   ✅
  Direct API works             Chat completions respond        ✅
  Fluxibri integration works   HTTP adapter registers          ✅
  No errors                    No errors in logs               ✅
  Performance acceptable       \< 5s latency                   ✅
  Backward compatible          All tests pass                  ✅

------------------------------------------------------------------------

# # Next Steps

**After Phase 1 Complete:** 1. Create Orchestrator Status API (Phase 2)
2. Build Fluxibri Web UI (Phase 3)

**Documentation**: - Full procedure:
`docs/technical/guides/ollama_VERSION_UPDATE_PROCEDURE.md` - Next
phase: `NEXT_STEPS_ollama_WEB_UI.md` - Executive summary:
`EXECUTIVE_SUMMARY_HTTP_WEB_UI.md`

------------------------------------------------------------------------

**Estimated Total Time**: 45 minutes to 1 hour **Risk Level**: LOW ✅
**Go-No-Go Decision**: **GO** ✅

Start Phase 1 immediately. All prerequisites met.
