# # The Problem

Running `./scripts/bootstrap/quickstart.sh` fails at the build phase
with:

``` bash
❌ Quickstart failed in build phase (log: logs/quickstart_20251020-150108.log)
```

The root cause: **6 critical configuration variables are missing from
`.env` file**.

# # The 6 Missing Variables

``` bash
1. REDIS_URL           ← Redis connection string
2. REDIS_HOST          ← Redis hostname for containers
3. ORCHESTRATOR_HOST   ← Orchestrator gRPC host
4. ORCHESTRATOR_GRPC_PORT ← Orchestrator gRPC port
5. ORCHESTRATOR_ADDR   ← Orchestrator combined address
6. STREAM_STOP_SEQUENCES ← Model-specific stop tokens
7. NODE_REGISTRY_BACKEND ← Multi-node configuration
```

# # Quick Fix

Add these lines to your `.env` file (after the MODEL_CACHE section):

``` bash
# =============================================================================
# Redis Configuration
# =============================================================================
REDIS_URL=redis://localhost:6379/0
REDIS_HOST=localhost
REDIS_PORT=6379
REDIS_DB=0
REDIS_PASSWORD=

# =============================================================================
# Orchestrator Configuration
# =============================================================================
ORCHESTRATOR_HOST=localhost
ORCHESTRATOR_GRPC_PORT=9000
ORCHESTRATOR_ADDR=localhost:9000
ORCHESTRATOR_HTTP_PORT=8100

# =============================================================================
# Streaming Configuration
# =============================================================================
STREAM_STOP_SEQUENCES="<end_of_turn>"

# =============================================================================
# Node Management
# =============================================================================
NODE_REGISTRY_BACKEND=file
```

# # Verification

After adding these variables:

``` bash
# 1. Clear previous build artifacts
rm -rf .env.runtime

# 2. Rerun quickstart
./scripts/quickstart.sh

# 3. Should succeed now!
```

# # What Each Variable Does

  ------------------------------------------------------------------------
  Variable                  Purpose        Development Value
  ------------------------- -------------- -------------------------------
  `REDIS_URL`               Full Redis     `redis://localhost:6379/0`
                            connection     
                            string         

  `REDIS_HOST`              Redis hostname `localhost`
                            (for           
                            containers in  
                            Docker)        

  `ORCHESTRATOR_HOST`       Where the job  `localhost`
                            router listens 

  `ORCHESTRATOR_ADDR`       Combined       `localhost:9000`
                            host:port      

  `STREAM_STOP_SEQUENCES`   Stop tokens    `"<end_of_turn>"`
                            for streaming  
                            LLM output     

  `NODE_REGISTRY_BACKEND`   Single-host vs `file` (single-host)
                            multi-node     
  ------------------------------------------------------------------------

# # Why This Happened

-   ✅ Code was updated to validate these new service variables
-   ✅ Model configuration variables are in `.env`
-   ❌ Service configuration variables were never added to `.env`
-   ❌ `.env` file appears to be from an older version

# # Related Issues

-   The warnings about `ONNX_MODEL_REPO` and `ONNX_MODEL_PATH` are
    separate (already shown in logs) but don't block the build
-   HF_TOKEN placeholder `hf_your_token_here` should also be replaced
    with your actual token from https://huggingface.co/settings/tokens

------------------------------------------------------------------------

**For complete technical analysis, see**:
`RESEARCH_CONFIGURATION_MISSING_2025-10-20.md`
