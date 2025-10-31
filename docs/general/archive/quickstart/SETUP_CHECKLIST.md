---
title: "Fluxibri Setup Checklist (Archive)"
summary: Archived standalone checklist superseded by the complete setup guide.
updated: 2025-10-30
---

# Fluxibri Setup Checklist

> Use [docs/how-to/quickstart/COMPLETE_SETUP_GUIDE.md](../../../how-to/quickstart/COMPLETE_SETUP_GUIDE.md) for the canonical checklist and instructions.

Use this checklist to track your setup progress. Estimated total time:
**30-45 minutes** (first time)

------------------------------------------------------------------------

# # ✅ Phase 1: Prerequisites (5 min)

-   [ ] **Docker installed** - `docker --version` (must be 20.10+)
-   [ ] **Docker Compose V2** - `docker compose version` (not V1)
-   [ ] **Git installed** - `git --version`
-   [ ] **8GB+ RAM available** - Check system resources
-   [ ] **15GB+ free disk space** - For models and images
-   [ ] **Network connectivity** - Can reach huggingface.co

**Troubleshooting:**

``` bash
# If Docker not installed:
# → Go to: https://docs.docker.com/get-docker/

# If using Docker Compose V1:
# → Upgrade to V2: https://docs.docker.com/compose/install/
```

------------------------------------------------------------------------

# # ✅ Phase 2: Clone & Configure (5 min)

-   [ ] **Clone repository**

    ``` bash
    git clone https://github.com/mfahsold/fluxibri_core.git
    cd fluxibri_core
    ```

-   [ ] **Verify directory structure**

    ``` bash
    ls -la | grep -E "Dockerfile|docker-compose|scripts|cmd|pkg"
# Should show Dockerfile, docker-compose.yml, scripts/, etc.
    ```

-   [ ] **Create .env.local**

    ``` bash
    cp .env.example .env.local
    ```

-   [ ] **Get Hugging Face token** (if needed)

    - Go to: https://huggingface.co/settings/tokens
    - Create "New token" → Copy value
    - Add to .env.local: `HF_TOKEN=hf_xxx...`
    - **See:** `docs/how-to/quickstart/COMPLETE_SETUP_GUIDE.md#hugging-face-token-setup-quick-fix`
        for details

-   [ ] **Review .env.local settings** (optional)

    ``` bash
    nano .env.local
# Check: FLUXIBRI_BACKEND, API_PORT, OPEN_WEBUI_PORT
    ```

------------------------------------------------------------------------

# # ✅ Phase 3: Build (10-15 min)

-   [ ] **Install & Build**

    ``` bash
    ./scripts/quickstart.sh
# Takes 5-15 minutes (includes model download)
    ```

-   [ ] **Verify CLI built**

    ``` bash
    ./fluxibri --version
# Should show: fluxibri v0.0.1
    ```

-   [ ] **Verify Docker images**

    ``` bash
    docker images | grep fluxibri
# Should show: api_server, orchestrator, retriever
    ```

**Troubleshooting:**

``` bash
# If build fails:
./scripts/quickstart.sh --force-build --prebuild-all

# If HF token invalid:
# → Re-run: echo "HF_TOKEN=hf_new_token" >> .env.local
# → Then: ./scripts/quickstart.sh

# If out of disk:
docker system prune -a
# (Clears ~10GB)
```

------------------------------------------------------------------------

# # ✅ Phase 4: Spin-Up (30-60 sec)

-   [ ] **Start stack**

    ``` bash
    ./fluxibri up --non-interactive --quick
    ```

-   [ ] **Monitor startup** (in new terminal)

    ``` bash
    ./fluxibri logs -f
# Watch for "healthy" messages
    ```

-   [ ] **Verify health**

    ``` bash
    ./fluxibri self-check
# Should show all ✓ marks
    ```

-   [ ] **Check containers**

    ``` bash
    docker compose ps
# All should show "Up (healthy)"
    ```

**Expected container status:**

    redis              Up (healthy)
    ollama            Up (healthy)
    orchestrator       Up (healthy)
    api_server         Up (healthy)
    retriever          Up (healthy)
    open-webui         Up (healthy)

**Troubleshooting:**

``` bash
# If service is "Exited":
docker logs fluxibri-orchestrator-1 --tail=50

# If "Port already in use":
lsof -i :8100  # Check what's using port
kill -9 <PID>  # Kill it
# Or change port: echo "API_PORT=8101" >> .env.local

# If out of memory:
echo "ollama_GPU_LAYERS=10" >> .env.local
docker compose restart ollama
```

------------------------------------------------------------------------

# # ✅ Phase 5: Manual Testing (10-15 min)

# ## Option A: Quick Test (5 min)

-   [ ] **Access Open Web UI**

    - URL: `http://localhost:3000`
    - Login: `admin` / `admin`

-   [ ] **Send test message**

    - Message: "What is 2+2?"
    - Should respond within 5-30 seconds

-   [ ] **First response timing** (normal: 45-60 sec for cold start)

        Second response: 2-5 seconds (model cached)

# ## Option B: Direct API Test (5 min)

-   [ ] **Test health endpoint**

    ``` bash
    curl -s http://localhost:8100/health | jq
# Should return: {"status":"ok","version":"v0.0.1"}
    ```

-   [ ] **Test chat endpoint**

    ``` bash
    curl -X POST http://localhost:8100/v1/chat/completions \
      -H "Content-Type: application/json" \
      -d '{
        "model": "mistral-7b",
        "messages": [{"role": "user", "content": "Hi"}],
        "stream": false,
        "max_tokens": 50
      }' | jq
    ```

-   [ ] **Check response format**

    - Has `choices[0].message.content`
    - Has `usage` with token counts
    - No errors in response

# ## Option C: Orchestration Verification (5 min)

-   [ ] **Watch orchestrator logs**

    ``` bash
    docker logs fluxibri-orchestrator-1 -f
    ```

-   [ ] **Send test query** (in another terminal)

    ``` bash
    curl -X POST http://localhost:8100/v1/chat/completions \
      -H "Content-Type: application/json" \
      -d '{"model":"mistral-7b","messages":[{"role":"user","content":"Hi"}],"stream":false,"max_tokens":50}' \
      > /dev/null
    ```

-   [ ] **Check orchestrator logs for**

    - `"Query complexity: X.X"`
    - `"Backend selection: ollama"`
    - `"Response time: Xms"`

------------------------------------------------------------------------

# # ✅ Phase 6: Integration Testing (Optional - 20-30 min)

-   [ ] **Run automated test suite**

    ``` bash
    chmod +x docs/testing/LLM_D_ORCHESTRATION_TEST_GUIDE.md
# Follow individual test cases
    ```

-   [ ] **Test streaming response**

    ``` bash
    curl -X POST http://localhost:8100/v1/chat/completions \
      -H "Content-Type: application/json" \
      -d '{"model":"mistral-7b","messages":[{"role":"user","content":"Count 1-5"}],"stream":true,"max_tokens":50}' \
      -N
# Should see chunks: data: {"choices":[{"delta":{"content":"1"}}]}
    ```

-   [ ] **Test error handling (RFC 7807)**

    ``` bash
# Send invalid JSON
    curl -X POST http://localhost:8100/v1/chat/completions \
      -H "Content-Type: application/json" \
      -d '{ invalid }' | jq
# Should return 400 with error details
    ```

-   [ ] **Performance baseline**

    ``` bash
# First request (cold): ~45 seconds
# Second request (warm): ~2-5 seconds
# Streaming: <2 seconds to first token
    ```

------------------------------------------------------------------------

# # ✅ Phase 7: Graceful Shutdown

-   [ ] **Stop stack gracefully**

    ``` bash
    ./fluxibri down
# Takes 5-10 seconds
    ```

-   [ ] **Verify cleanup**

    ``` bash
    docker compose ps
# Should show nothing (all containers removed)
    ```

-   [ ] **Check disk cleanup**

    ``` bash
    docker system df
# Models cache preserved, containers removed
    ```

------------------------------------------------------------------------

# # 📊 Performance Baseline (For Reference)

Record these baseline numbers for your system:

  Metric                      Expected      Your System
  --------------------------- ------------- --------------
  Installation time           \~10-15 min   \_\_\_\_\_\_
  Build time (first)          \~15 min      \_\_\_\_\_\_
  Build time (warm)           \<2 min       \_\_\_\_\_\_
  Spin-up time                \~30-60 sec   \_\_\_\_\_\_
  Cold request (model load)   \~45 sec      \_\_\_\_\_\_
  Warm request (cached)       \~2-5 sec     \_\_\_\_\_\_
  Streaming (first token)     \<2 sec       \_\_\_\_\_\_
  Parallel (5 requests)       \~10-15 sec   \_\_\_\_\_\_
  Graceful shutdown           \~5-10 sec    \_\_\_\_\_\_

------------------------------------------------------------------------

# # 🐛 Common Issues & Quick Fixes

  -------------------------------------------------------------------------------
  Issue                         Quick Fix
  ----------------------------- -------------------------------------------------
  `docker: command not found`   Install Docker:
                                https://docs.docker.com/get-docker/

  `Port already in use`         `lsof -i :8100 && kill -9 <PID>` or change port
                                in .env.local

  `HF token hangs`              Skip CLI check, token validated during build

  `401 Unauthorized`            Create new HF token at
                                https://huggingface.co/settings/tokens

  `Out of memory`               Set `ollama_GPU_LAYERS=10` in .env.local

  `Model download timeout`      Check internet, retry build after 1-2 hours

  `Service won't start`         Check logs:
                                `docker logs fluxibri-orchestrator-1 --tail=50`

  `Slow response time`          First request loads model (\~45s). Second should
                                be \<5s

  `Open Web UI blank`           Wait 30 seconds for startup, then refresh browser

  `Cannot connect to daemon`    Ensure Docker running: `docker ps`
  -------------------------------------------------------------------------------

------------------------------------------------------------------------

# # 📚 Reference Documentation

-   **Complete Setup Guide:**
    `docs/how-to/quickstart/COMPLETE_SETUP_GUIDE.md`
-   **HF Token Setup:**
    `docs/how-to/quickstart/COMPLETE_SETUP_GUIDE.md#hugging-face-token-setup-quick-fix`
-   **Testing Guide:** `docs/testing/LLM_D_ORCHESTRATION_TEST_GUIDE.md`
-   **Quick Start:** `QUICKSTART_OPEN_WEBUI.md`
-   **Graceful Shutdown:**
    `docs/technical/reviews/GRACEFUL_SHUTDOWN_ANALYSIS.md`

------------------------------------------------------------------------

# # 🎯 Success Criteria

✅ You've successfully installed Fluxibri when:

1.  `docker compose ps` shows all services "Up (healthy)"
2.  `curl http://localhost:8100/health` returns 200 OK
3.  `curl http://localhost:8100/v1/chat/completions` returns valid
    response
4.  Open Web UI accessible at `http://localhost:3000`
5.  Test message responds within 30 seconds
6.  `./fluxibri down` stops stack cleanly

------------------------------------------------------------------------

# # 📞 Next Steps

-   **Explore:** Try different queries in Open Web UI
-   **Monitor:** Watch orchestrator logs during queries
-   **Benchmark:** Record performance baseline (table above)
-   **Deploy:** Follow AGENTS.md for production deployment
-   **Contribute:** See CONTRIBUTING.md for development

------------------------------------------------------------------------

# # ⏱️ Time Breakdown

  Phase                   Duration        Status
  ----------------------- --------------- ---------------
  1\. Prerequisites       5 min           ⏳
  2\. Clone & Configure   5 min           ⏳
  3\. Build               10-15 min       ⏳
  4\. Spin-Up             1 min           ⏳
  5\. Testing             5-15 min        ⏳
  6\. Integration Tests   20-30 min       ⏳ (optional)
  7\. Shutdown            1 min           ⏳
  **Total (Basic)**       **30-40 min**   ✅
  **Total (Full)**        **50-60 min**   ✅

------------------------------------------------------------------------

**Ready to start?** Begin with Phase 1 ☝️

Once complete, you'll have a production-ready AI inference stack running
locally! 🚀
