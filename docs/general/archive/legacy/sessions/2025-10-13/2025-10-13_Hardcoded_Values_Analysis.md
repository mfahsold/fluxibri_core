---
title: "Hardcoded Values Analysis - Migration to Viper"
summary: Identifying and fixing hardcoded configuration values in quickstart scripts
updated: 2025-10-13
---

# # Problem Statement

**User Request**: "möglichst keine hardcoded values benutzen, sondern alles durch das global Konfigurationsmanagement in viper geregelt ist"

**Current State**: Bash scripts in `scripts/quickstart/` use hardcoded defaults like:
- `localhost:5000` (registry)
- `:6379` (Redis)
- `:9000` (orchestrator)
- `:9001` (retriever)
- `:8100` (API server)

**Issue**: These values should come from Viper configuration system, not shell script fallbacks.

# # Current Hardcoded Values

# ## Registry (localhost:5000)

**Locations**:
```bash
# scripts/quickstart/prepare.sh:146
local registry="${REGISTRY:-localhost:5000}"

# scripts/quickstart/deploy.sh:65,152,198
local registry="${REGISTRY:-localhost:5000}"

# scripts/quickstart/build.sh:264
registry="${REGISTRY:-localhost:5000}"
```

**Impact**: 5 occurrences across 3 files

# ## Redis (127.0.0.1:6379)

**Locations**:
```bash
# scripts/quickstart/test_quick.sh:175,183,189
# Comments and log messages reference 127.0.0.1:6379
```

**Impact**: 3 occurrences in test script

# ## gRPC Ports (9000, 9001, etc.)

**Current State**: Not found in quickstart scripts (good!)

**Reason**: These are in `.env` / `config.toml` already ✅

# # Solution Design

# ## Architecture

**Problem**: Bash scripts can't directly call Go/Viper functions

**Solution**: Use `config_helper` command-line tool (already exists!)

**Pattern** (from `AGENTS.md`):
```bash
# In shell scripts: Query Viper config from bash
REDIS_HOST=$(go run ./cmd/config_helper get REDIS_HOST)
REDIS_PORT=$(go run ./cmd/config_helper get REDIS_PORT)
```

# ## Existing Config Helper

Let me check if `cmd/config_helper` exists:

<function_calls>
<invoke name="file_search">
<parameter name="query">cmd/config_helper/main.go