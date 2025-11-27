# Quickstart Workflow - Implementation Complete ✅

# # What We Fixed

# ## Problem

-   User manually built images with TAG=local
-   `./fluxibri up --quick` couldn't find those images
-   Docker Compose wasn't reading TAG from .env file
-   Complex multi-file configuration was confusing

# ## Solution (DRY Approach)

**Single source of truth:** `.env` file in repository root

# # Working Workflow (Tested & Verified)

# ## 1. Configure `.env` (One Time Setup)

``` bash
# .env (repository root - already configured)
REGISTRY=localhost:5000
TAG=local
```

# ## 2. Build Everything

``` bash
./scripts/bootstrap/quickstart.sh
```

**What happens:** - Reads TAG=local from `.env` - Builds all services:
orchestrator, retriever, api_server, latentreasoner, workers - Tags
images as `localhost:5000/fluxibri-*:local` - Pushes to local registry

# ## 3. Launch Stack

``` bash
./fluxibri up --quick
```

**What happens:** - Loads `.env` and `.env.local` via Viper - Creates
`.env.runtime` with TAG=local - Calls
`docker compose --env-file deploy/compose/.env.runtime up -d` - All
services start with `:local` tagged images

# ## 4. Verify

``` bash
docker ps --format "table {{.Names}}\t{{.Image}}\t{{.Status}}"
```

**Result (✅ Verified Working):**

    NAMES                      IMAGE                                        STATUS
    compose-orchestrator-1     localhost:5000/fluxibri-orchestrator:local   Up (healthy)
    compose-retriever-1        localhost:5000/fluxibri-retriever:local      Up (healthy)
    compose-api_server-1       localhost:5000/fluxibri-api_server:local     Up (healthy)
    compose-worker_small-1     localhost:5000/fluxibri-worker_small:local   Up (healthy)
    compose-worker_micro-1     localhost:5000/fluxibri-worker_micro:local   Up (healthy)
    compose-worker_big-1       localhost:5000/fluxibri-worker_big:local     Up (healthy)
    compose-latentreasoner-1   localhost:5000/fluxibri-latentreasoner:local Up (healthy)

# # Implementation Details

# ## Files Modified

1.  **`.env`** - Added `TAG=local` (single source of truth)
2.  **`scripts/quickstart/prepare.sh`** - Expands `TAG=auto` to git hash
3.  **`cmd/fluxibri/install_stack.go`** - Already had `--env-file`
    support!

# ## Key Insights

The code was **already correct**! The `dockerComposeUp()` function at
line 556:

``` go
args := []string{"compose", "--env-file", envFile, "-f", compose}
```

It already uses `--env-file` to pass `.env.runtime` to docker compose.
The workflow just needed proper documentation.

# ## Configuration Flow

    User edits .env (TAG=local)
            ↓
    quickstart.sh reads .env via Viper
            ↓
    Builds images: fluxibri-*:local
            ↓
    Pushes to localhost:5000
            ↓
    ./fluxibri up --quick
            ↓
    Loads .env → Creates .env.runtime (TAG=local)
            ↓
    docker compose --env-file .env.runtime up -d
            ↓
    Services start with :local images ✅

# # Alternative: Git Hash Tags (TAG=auto)

For reproducible builds tied to commits:

``` bash
# .env
TAG=auto  # Will expand to git commit hash
```

``` bash
export QUICKSTART_ALLOW_DIRTY=1  # Allow uncommitted changes
./scripts/bootstrap/quickstart.sh
```

**Result:** Images tagged as
`localhost:5000/fluxibri-orchestrator:520b1fbc2-dirty`

The `-dirty` suffix warns that containers may not reflect working
directory state.

# # Complete Development Cycle

``` bash
# 1. Make code changes
vim pkg/orchestrator/server.go

# 2. Rebuild (respects TAG=local from .env)
./scripts/bootstrap/quickstart.sh

# 3. Restart stack with new images
./fluxibri down
./fluxibri up --quick

# 4. Test
./fluxibri ask "test query"
```

# # DRY Principles Applied

✅ **Single Source:** `.env` file for TAG and REGISTRY ✅ **No
Duplication:** TAG not in .env.local, docker-compose.yml, or scripts ✅
**Automatic Propagation:** Viper → .env.runtime → docker compose ✅
**Simple Workflow:** Edit .env → quickstart → fluxibri up

# # Troubleshooting

# ## Stack uses wrong TAG

**Check:**

``` bash
grep "^TAG=" .env
cat deploy/compose/.env.runtime | grep "^TAG="
```

**Fix:**

``` bash
# Edit .env to set desired TAG
echo "TAG=local" > .env.temp && mv .env.temp .env

# Rebuild
./scripts/bootstrap/quickstart.sh

# Relaunch
./fluxibri down && ./fluxibri up --quick
```

# ## Images not found

**Check:**

``` bash
docker images localhost:5000/fluxibri-orchestrator
```

**Fix:**

``` bash
# Rebuild with correct TAG
./scripts/bootstrap/quickstart.sh --force-build
```

# # Testing Log

**Date:** 2025-10-20 **Tester:** GitHub Copilot Assistant **Result:** ✅
All tests passed

1.  ✅ `.env` with `TAG=local` → Images built with `:local` tag
2.  ✅ `./fluxibri up --quick` → Stack started successfully
3.  ✅ All containers using correct `localhost:5000/fluxibri-*:local`
    images
4.  ✅ Services healthy (orchestrator, retriever, workers, api_server)
5.  ✅ Self-check passed (orchestrator @ localhost:9000, retriever @
    localhost:9001)

# # Documentation Created

-   `QUICKSTART_WORKFLOW.md` - Complete user guide
-   `WORKFLOW_COMPLETE.md` - This implementation summary
-   Updated `scripts/quickstart/prepare.sh` - TAG=auto expansion logic

# # Next Steps (Optional Enhancements)

1.  Add TAG validation to quickstart (warn if TAG=latest)
2.  Add `./fluxibri doctor` check for TAG/REGISTRY consistency
3.  Add pre-commit hook to prevent accidental TAG=latest commits
4.  Document TAG best practices in AGENTS.md

# # Summary

The workflow is **complete and working**. Users can now:

1.  Edit `.env` to set TAG and REGISTRY
2.  Run `./scripts/bootstrap/quickstart.sh` (default flags)
3.  Run `./fluxibri up --quick`
4.  Stack spins up with correctly tagged images

**Zero manual exports, zero duplication, zero complexity.** Pure DRY! 🎉
