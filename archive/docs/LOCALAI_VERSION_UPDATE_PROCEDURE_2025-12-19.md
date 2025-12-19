---
title: "LOCALAI VERSION UPDATE PROCEDURE (Archived)"
summary: "Archived legacy Fluxibri v1 documentation."
updated: 2025-12-19
---

# # Update Strategy: Safe & Tested

# ## Current Setup

-   **ollama Version**: v3.0.0 (from docker-compose.yml)
-   **API Port**: 8080
-   **Feature Set**: Chat completions, model loading, WebUI
-   **Status**: Working with Fluxibri HTTP backend adapter

# ## Latest ollama Features (Oct 2025)

-   vLLM backend (10-50× faster)
-   SGLang backend (structured output)
-   Streaming improvements
-   Vision model support
-   Function calling
-   Token usage tracking
-   Hot-swap models (no restart)

------------------------------------------------------------------------

# # Step 1: Identify Latest Version

# ## Check GitHub Releases

``` bash
# Using GitHub CLI (if available)
gh release list --repo mudler/ollama --limit 10

# Or manually check
curl -s https://api.github.com/repos/mudler/ollama/releases \
  | jq '.[] | {tag_name, published_at}' | head -20
```

# ## Check Docker Hub

``` bash
docker pull ollama/ollama:latest
docker run --rm ollama/ollama:latest --version
```

# ## Current Latest (as of Oct 2025)

**Expected**: v3.1.0 or later

------------------------------------------------------------------------

# # Step 2: Create Test Branch

``` bash
# Create isolated test branch
git checkout -b feature/ollama-upgrade-v3.1.0
```

------------------------------------------------------------------------

# # Step 3: Update docker-compose.yml

# ## Before (Current)

``` yaml
ollama:
  image: ollama/ollama:v3.0.0
  ports:
    - "8080:8080"
# ... rest of config
```

# ## After (Updated)

``` yaml
ollama:
  image: ollama/ollama:v3.1.0  # Updated version
  ports:
    - "8080:8080"
# ... rest unchanged
```

# ## Command

``` bash
# Edit docker-compose.yml
sed -i 's/ollama:v3\.0\.0/ollama:v3.1.0/g' deploy/compose/docker-compose.yml

# Verify change
grep "ollama/ollama" deploy/compose/docker-compose.yml
```

------------------------------------------------------------------------

# # Step 4: Pull New Image & Test in Dev

``` bash
# Pull latest image
docker pull ollama/ollama:v3.1.0

# Inspect new version
docker inspect ollama/ollama:v3.1.0 --format='{{.Config.Env}}' | grep -i version
```

# ## Smoke Test: Check Available Endpoints

``` bash
# Start ollama with new version
docker run --rm -it \
  -p 8080:8080 \
  -v $(pwd)/models:/models \
  ollama/ollama:v3.1.0

# In another terminal, wait for startup
sleep 20

# Test endpoints
curl -s http://localhost:8080/v1/models | jq '.data | length'
curl -s http://localhost:8080/docs | head -20
```

# ## Check Breaking Changes

``` bash
# Compare API endpoints between versions
# (Usually documented in CHANGELOG)

# Expected endpoints (should remain):
# - GET /v1/models
# - POST /v1/chat/completions
# - POST /v1/embeddings
# - POST /v1/audio/transcriptions
# - POST /v1/images/generations
```

------------------------------------------------------------------------

# # Step 5: Full Stack Test

# ## Start Entire Stack with New Version

``` bash
# Stop running stack
docker compose -f deploy/compose/docker-compose.yml down

# Update compose file if using environment
TAG=v3.1.0 ./scripts/quickstart.sh --build-only

# Or just restart with new image
docker compose -f deploy/compose/docker-compose.yml up -d

# Wait for all services
sleep 30

# Verify all running
docker compose -f deploy/compose/docker-compose.yml ps
```

# ## Run Integration Tests

``` bash
# Test ollama endpoint directly
curl -X POST http://localhost:8080/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{
    "model": "gpt-3.5-turbo",
    "messages": [{"role": "user", "content": "What is 2+2?"}],
    "stream": false
  }' | jq '.choices[0].message.content'

# Test through Fluxibri API
curl -X POST http://localhost:8100/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{
    "model": "gpt-3.5-turbo",
    "messages": [{"role": "user", "content": "Hello ollama!"}]
  }' | jq '.choices[0].message.content'

# Test streaming
curl -X POST http://localhost:8080/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{
    "model": "gpt-3.5-turbo",
    "messages": [{"role": "user", "content": "Count to 5"}],
    "stream": true
  }'

# Test embeddings
curl -X POST http://localhost:8080/v1/embeddings \
  -H "Content-Type: application/json" \
  -d '{"model": "text-embedding-ada-002", "input": "hello"}'
```

# ## Check Logs for Issues

``` bash
# ollama logs
docker compose -f deploy/compose/docker-compose.yml logs ollama --tail=100 | grep -i error

# Orchestrator logs (should show HTTP backend registration)
docker compose -f deploy/compose/docker-compose.yml logs orchestrator | grep -i "registered\|virtual\|http"

# API server logs
docker compose -f deploy/compose/docker-compose.yml logs api_server | tail -20
```

# ## Validate Cascade Still Works

``` bash
# Test big tier (ollama)
./fluxibri ask "What is the capital of France?" --model gpt-3.5-turbo --tier big

# Test small tier (Ollama)
./fluxibri ask "Hello Ollama" --model qwen --tier small

# Test micro tier
./fluxibri ask "Hi" --model qwen --tier micro

# Verify correct backends used
docker compose -f deploy/compose/docker-compose.yml logs orchestrator | grep -i "executing.*http"
```

------------------------------------------------------------------------

# # Step 6: Regression Tests

# ## API Compatibility

``` bash
# Ensure all expected fields are returned
RESPONSE=$(curl -s -X POST http://localhost:8080/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{
    "model": "gpt-3.5-turbo",
    "messages": [{"role": "user", "content": "test"}]
  }')

# Check required fields
echo "$RESPONSE" | jq 'keys'
# Expected: ["id", "object", "created", "model", "choices", "usage"]

# Verify token counting
echo "$RESPONSE" | jq '.usage'
# Expected: {"completion_tokens": X, "prompt_tokens": Y, "total_tokens": Z}
```

# ## Performance Check

``` bash
# Time a request
time curl -s -X POST http://localhost:8080/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{
    "model": "gpt-3.5-turbo",
    "messages": [{"role": "user", "content": "test"}]
  }' > /dev/null

# Expected: ~1-5 seconds for CPU-only with Mistral 7B
# If significantly slower, might need tuning
```

# ## Memory Usage Check

``` bash
# Check container memory
docker stats ollama --no-stream

# Expected: 2-4 GB for Mistral 7B
# If exceeding 6GB, might need to adjust context size
```

------------------------------------------------------------------------

# # Step 7: Update Documentation

# ## Update AGENTS.md

    - **ollama Version**: v3.1.0 (updated from v3.0.0)
    - **Release Date**: YYYY-MM-DD
    - **Breaking Changes**: None / [list any if present]
    - **New Features**: [relevant features]

# ## Create Changelog Entry

# # Unreleased

# ## Changed
    - Updated ollama from v3.0.0 to v3.1.0
      - Improved streaming performance
      - Added vLLM backend support (optional)
      - Enhanced token counting accuracy
    - Updated docker-compose.yml to reflect new version
    - Verified HTTP backend adapter compatibility

# ## Fixed
    - None (clean update)

# ## Security
    - None

------------------------------------------------------------------------

# # Step 8: Commit & Push

``` bash
# Add changes
git add deploy/compose/docker-compose.yml CHANGELOG.md AGENTS.md

# Commit
git commit -m "chore(ollama): upgrade from v3.0.0 to v3.1.0

- Updated docker-compose.yml
- Verified HTTP backend adapter compatibility
- All integration tests passing
- No breaking API changes detected
- Performance comparable or improved"

# Push test branch
git push origin feature/ollama-upgrade-v3.1.0
```

------------------------------------------------------------------------

# # Step 9: Code Review & Merge

# ## Things to Check in Review

-   [ ] Version correctly updated in docker-compose.yml
-   [ ] No breaking API changes in test results
-   [ ] All endpoints respond correctly
-   [ ] Streaming works
-   [ ] Cascade routing works with new version
-   [ ] Performance acceptable or improved
-   [ ] CHANGELOG updated
-   [ ] Documentation updated

# ## Create Pull Request

``` bash
# PR title
ollama Update: v3.0.0 → v3.1.0

# PR description
# # Changes
- Updated ollama image version in docker-compose.yml
- Verified all API endpoints work correctly
- Tested with Fluxibri HTTP backend adapter
- No breaking changes detected

# # Testing
- ✅ Direct API endpoints tested
- ✅ Fluxibri cascade routing tested
- ✅ Streaming tested
- ✅ Embeddings tested
- ✅ Performance verified

# # Checklist
- [x] Tests pass
- [x] No API breaking changes
- [x] Documentation updated
- [x] Follows AGENTS.md guidelines
```

------------------------------------------------------------------------

# # Step 10: Deploy to Production

# ## When Safe to Deploy

``` bash
# After PR merged to main
git checkout main
git pull origin main

# Rebuild and deploy
./scripts/quickstart.sh --force-build

# Start new stack
./fluxibri up --quick

# Run smoke tests in production
./fluxibri ask "Production test with new ollama"
```

# ## Rollback Procedure (If Issues)

``` bash
# If new version has problems:
git revert <commit-hash>
git push origin main

# Rebuild with old version
./scripts/quickstart.sh --force-build

# Restart
./fluxibri down
./fluxibri up --quick
```

------------------------------------------------------------------------

# # Checklist: ollama Version Update

-   [ ] Identified latest version from GitHub/Docker Hub
-   [ ] Created test branch
-   [ ] Updated docker-compose.yml
-   [ ] Pulled new image
-   [ ] Ran smoke tests
-   [ ] Tested full stack integration
-   [ ] Verified cascade routing works
-   [ ] Checked logs for errors
-   [ ] Ran performance tests
-   [ ] Verified API compatibility
-   [ ] Updated CHANGELOG.md
-   [ ] Updated documentation
-   [ ] Committed changes
-   [ ] Created PR
-   [ ] Merged after review
-   [ ] Deployed to production
-   [ ] Verified production working

------------------------------------------------------------------------

# # Common Issues & Solutions

# ## Issue: Models Not Loading

**Symptom**: `GET /v1/models` returns empty list

**Solution**:

``` bash
# Check model cache directory
docker compose logs ollama | grep -i "loading\|model\|error"

# Ensure models volume is mounted correctly
docker volume inspect compose_models || mkdir -p models

# Restart ollama
docker compose restart ollama
sleep 10

# Try again
curl http://localhost:8080/v1/models
```

# ## Issue: Slow Responses After Update

**Symptom**: Requests take \>10 seconds

**Solution**:

``` bash
# Check if vLLM accidentally enabled
docker compose logs ollama | grep -i "vllm\|backend"

# Check resource usage
docker stats ollama

# May need to increase thread count
# Edit docker-compose.yml:
THREADS: 8  # Increase from 4
```

# ## Issue: Streaming Broken

**Symptom**: `curl ... stream: true` returns nothing

**Solution**:

``` bash
# This might be a ollama regression
# Check their GitHub issues

# For now, workaround:
# Test non-streaming endpoint
curl -X POST http://localhost:8080/v1/chat/completions \
  -d '{"stream": false, ...}'

# File issue if broken
```

# ## Issue: Fluxibri Says "Backend Unreachable"

**Symptom**: Orchestrator can't connect to ollama

**Solution**:

``` bash
# Check ollama is running
docker ps | grep ollama

# Check port mapping
docker compose -f deploy/compose/docker-compose.yml port ollama 8080

# Try direct connection
curl http://ollama:8080/v1/models

# If fails, may need to update Orchestrator code
# to handle new URL format
```

------------------------------------------------------------------------

# # References

-   ollama GitHub: https://github.com/mudler/ollama
-   ollama Releases: https://github.com/mudler/ollama/releases
-   ollama Changelog:
    https://github.com/mudler/ollama/blob/main/CHANGELOG.md
-   ollama Docker Hub: https://hub.docker.com/r/ollama/ollama
-   OpenAI API Compatibility: https://ollama.io/docs/getting-started/

------------------------------------------------------------------------

# # Timeline Estimate

  Step                Time           Notes
  ------------------- -------------- ---------------------------
  Identify version    5 min          Check releases
  Update config       5 min          Single file change
  Pull image          5-10 min       First pull cached
  Smoke tests         10 min         Quick endpoint checks
  Full stack test     15 min         All services startup
  Integration tests   15 min         API + cascade testing
  Documentation       10 min         CHANGELOG + docs
  Code review         15 min         Team review
  **Total**           **\~1 hour**   Could be 30 min if smooth

------------------------------------------------------------------------

# # Next: After Update Complete

Once ollama update is confirmed working:

1.  **Build Orchestrator Status API** (`cmd/orchestrator-status-api/`)
    - Expose cascade status as REST endpoint
    - Used by Fluxibri Web UI for dashboard
2.  **Scaffold Fluxibri Web UI** (Next.js)
    - Chat interface
    - Backend visualization
    - Performance metrics
3.  **Integrate Everything**
    - Web UI calls Orchestrator Status API
    - Shows cascade in action
    - Users can see which backend executing
