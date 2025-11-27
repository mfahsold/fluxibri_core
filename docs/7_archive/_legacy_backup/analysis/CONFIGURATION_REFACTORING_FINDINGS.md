# Configuration Refactoring: Analysis & Findings

**Date**: 2025-10-31
**Goal**: Eliminate hardcoded values and centralize all configuration
**Repository**: fluxibri_core

---

## Executive Summary

### Key Findings
- **Total Hardcoded URLs**: 201 instances across the codebase
- **Variables Without Defaults**: 284 out of 543 total variables
- **Configuration Coverage**: 194.4% (315 viper defaults for 162 .env variables)
- **Viper-Managed Variables**: 460 unique variables
- **Direct os.Getenv Calls**: 83 variables

### Overall Assessment
✅ **Good Foundation**: The codebase has excellent configuration infrastructure via Viper
⚠️ **Gaps**: Many variables lack defaults, causing fragile deployments
🎯 **Opportunity**: Systematically adding defaults will enable true multi-environment support

---

## Analysis Methodology

### Tools Created

#### 1. **find_hardcoded_values.sh** (Bash Script)
**Purpose**: Pattern-based detection of hardcoded values
**Location**: `scripts/analysis/find_hardcoded_values.sh`

**Patterns Searched**:
- URLs and hosts: `localhost`, `127.0.0.1`, `0.0.0.0` with ports
- Standalone ports: `:8080`, `:9000`, etc.
- HTTP/HTTPS URLs
- Go time.Duration expressions: `time.Second`, `time.Minute`
- Duration strings: `30s`, `5m`, etc.
- File paths: `/tmp/`, `$HOME/`, `/usr/`, `/etc/`, `/var/`
- Magic numbers in constants

**Exclusions**:
- Vendor dependencies
- Node modules
- Git metadata
- Archived documentation

**Output**:
- `docs/analysis/hardcoded_*.txt` - Detailed matches per category
- `docs/analysis/hardcoded_summary.md` - Statistical summary

**Usage**:
```bash
./scripts/analysis/find_hardcoded_values.sh [output_dir]
```

#### 2. **analyze_config_usage.py** (Python Script)
**Purpose**: Semantic analysis of configuration usage patterns
**Location**: `scripts/analysis/analyze_config_usage.py`

**Analysis Types**:
1. **Variable Definition** - Parse `.env` for defined variables
2. **Viper Defaults** - Extract `viper.SetDefault()` calls with values
3. **Viper Lookups** - Find `viper.Get*()` usage with file/line numbers
4. **os.Getenv Lookups** - Identify direct environment variable access
5. **Coverage Analysis** - Compare defined vs. used variables
6. **Gap Identification** - Find variables without defaults

**Output**:
- `docs/analysis/config_analysis.json` - Machine-readable results
- `docs/analysis/config_analysis_report.md` - Human-readable report
- `docs/analysis/config_refactoring_todos.md` - Actionable checklist

**Usage**:
```bash
python3 scripts/analysis/analyze_config_usage.py --repo-root . --output-dir docs/analysis
```

---

## Detailed Findings

### Category 1: URL & Port Configuration (CRITICAL)

**Impact**: Blocks multi-environment deployment

**Top Offenders**:
| Component | Hardcoded Value | Occurrences | Priority |
|-----------|----------------|-------------|----------|
| Orchestrator | `localhost:9000` | 15+ | P0 |
| Ollama | `http://localhost:11434` | 12+ | P0 |
| API Server | `http://localhost:8100` | 8+ | P0 |
| Embed Server | `http://localhost:8123`, `:8125` | 6+ | P0 |
| Build Coordinator | `http://localhost:8088` | 3+ | P1 |
| Registry | `localhost:5000` | 8+ | P0 |
| MCP Gateway | `http://localhost:8200` | 2+ | P1 |

**Example Issues**:
```go
// cmd/api_server/main.go:242
orchestratorAddr := "localhost:9000"  // Should use config

// cmd/embed_server/main.go:159
const DefaultEndpoint = "http://localhost:8123"  // Hardcoded default

// pkg/builder/build.go:54
registry := "localhost:5000"  // No fallback
```

### Category 2: Timeout Configuration (IMPORTANT)

**Impact**: Reduces flexibility, complicates debugging

**Patterns Found**:
- HTTP client timeouts: 30s, 60s, 120s (20+ instances)
- gRPC keepalive: 5m time, 20s timeout (10+ instances)
- Test timeouts: 30s default (15+ test files)
- Retry backoffs: 200ms-5s (5+ instances)

**Example Issues**:
```go
// cmd/mcp_gateway/main.go:75-77
ReadTimeout:  30 * time.Second,  // Hardcoded
WriteTimeout: 30 * time.Second,  // Hardcoded
IdleTimeout:  120 * time.Second, // Hardcoded

// pkg/embedding/phi_mini.go:34
Timeout: 10 * time.Second,  // No configuration option
```

### Category 3: File Path Configuration (CRITICAL)

**Impact**: Prevents containerization, breaks multi-user setups

**Patterns Found**:
- Model cache: `/tmp/fluxibri-models`, `$HOME/fluxibri-models`
- Temporary files: `/tmp/*` (30+ references)
- System paths: `/usr/local/lib/*`, `/etc/*`, `/var/*`
- Log files: `logs/fluxi.log`

**Example Issues**:
```go
// cmd/download_models_env/main.go:89
cache := "/tmp/fluxibri-models"  // Hardcoded temp directory

// pkg/gpu/vulkan.go:26-27
"/etc/vulkan/icd.d",  // System-specific path
```

### Category 4: Magic Numbers (NICE TO HAVE)

**Impact**: Reduces code readability

**Examples**:
```go
// pkg/redisutil/index.go:20
const embedDim = 384  // Should be configurable

// pkg/localaimiddleware/metrics.go:204
const avgPowerWatts = 100.0  // Hardcoded estimate

// pkg/warpstore/pools.go:13
const MaxDims = 4096  // Fixed limit
```

---

## Configuration Architecture Analysis

### Current State (Viper + .env)

**Strengths**:
1. ✅ Centralized defaults in `pkg/config/env.go`
2. ✅ Hierarchical overrides: ENV > .env.local > .env > defaults
3. ✅ Type-safe access via Viper
4. ✅ Well-documented in `.env.example`

**Weaknesses**:
1. ⚠️ 284 variables (52%) lack defaults
2. ⚠️ Inconsistent usage (83 direct `os.Getenv` calls)
3. ⚠️ Hardcoded fallbacks in business logic
4. ⚠️ No validation of required variables

### Configuration Hierarchy

```
┌─────────────────────────────────────────────┐
│ 1. Runtime ENV (highest precedence)         │
│    - Docker compose environment:            │
│    - Process environment                     │
└─────────────────────────────────────────────┘
                    ▼
┌─────────────────────────────────────────────┐
│ 2. .env.local (machine-specific)            │
│    - Gitignored                             │
│    - Developer overrides                     │
└─────────────────────────────────────────────┘
                    ▼
┌─────────────────────────────────────────────┐
│ 3. .env (repository defaults)               │
│    - Version controlled                      │
│    - Base configuration                      │
└─────────────────────────────────────────────┘
                    ▼
┌─────────────────────────────────────────────┐
│ 4. Viper Defaults (code)                     │
│    - pkg/config/env.go                       │
│    - Last resort fallbacks                   │
└─────────────────────────────────────────────┘
```

### Most Used Variables

| Variable | Usage Count | Has Default |
|----------|-------------|-------------|
| `REDIS_HOST` | 24 | ✅ |
| `FLUXIBRI_BACKEND` | 12 | ✅ |
| `REDIS_PORT` | 12 | ✅ |
| `REDIS_PASSWORD` | 12 | ✅ |
| `SMALL_MODEL_PATH` | 10 | ✅ |
| `ORCHESTRATOR_HOST` | 9 | ✅ |
| `PHI_MINI_ENDPOINT` | 9 | ❌ Missing |
| `MODEL_REGISTRY` | 7 | ❌ Missing |
| `WARP_EMBED_ENDPOINT` | 6 | ❌ Missing |

---

## Lessons Learned

### What Works Well

1. **Viper Integration** - Type-safe, hierarchical configuration
2. **Documentation** - `.env.example` provides clear guidance
3. **Docker Compose Overrides** - Container networking handled well
4. **Test Isolation** - Separate test configurations

### What Needs Improvement

1. **Consistency** - Mix of Viper and `os.Getenv` creates confusion
2. **Validation** - No runtime checks for required variables
3. **Defaults** - Many variables lack sensible fallbacks
4. **Documentation** - Variable interdependencies not clearly documented

### Best Practices Identified

1. ✅ **Always provide Viper defaults** for optional variables
2. ✅ **Document in `.env.example`** with comments
3. ✅ **Use GetStringWithFallback** for backward compatibility
4. ✅ **Group related config** (Redis, gRPC, Model paths)
5. ✅ **Validate early** - Check config at startup, not runtime

---

## Refactoring Strategy

### Phase 1: URL & Port Configuration (2-3 hours)
**Goal**: Enable multi-environment deployment

**Actions**:
1. Add defaults to `pkg/config/env.go`:
   - `ORCHESTRATOR_HOST`, `ORCHESTRATOR_GRPC_PORT`
   - `EMBED_HTTP_HOST`, `EMBED_HTTP_PORT`, `EMBED_GRPC_PORT`
   - `BUILD_COORDINATOR_HOST`, `BUILD_COORDINATOR_PORT`
   - `STATUS_API_HOST`, `STATUS_API_PORT`
   - `MCP_GATEWAY_HOST`, `MCP_GATEWAY_PORT`

2. Replace hardcoded values in ~25 Go files
3. Update `.env.example` with new variables
4. Test with different host/port combinations

**Success Criteria**:
- ✅ All services start with custom ports
- ✅ No hardcoded `localhost` in non-test code
- ✅ Docker compose uses configurable endpoints

### Phase 2: Timeout Configuration (2-3 hours)
**Goal**: Improve flexibility and debugging

**Actions**:
1. Add timeout defaults to `pkg/config/env.go`:
   - `HTTP_READ_TIMEOUT`, `HTTP_WRITE_TIMEOUT`, `HTTP_IDLE_TIMEOUT`
   - `HTTP_CLIENT_TIMEOUT`, `HTTP_CLIENT_MAX_RETRIES`
   - `GRPC_KEEPALIVE_TIME`, `GRPC_KEEPALIVE_TIMEOUT` (already exists)
   - `TEST_DEFAULT_TIMEOUT`, `WORKER_BACKOFF_MIN`, `WORKER_BACKOFF_MAX`

2. Replace hardcoded timeouts in ~40 Go files
3. Update `.env.example` with timeout configuration section

**Success Criteria**:
- ✅ All timeouts configurable via environment
- ✅ Consistent timeout handling across services
- ✅ Tests use configurable timeouts

### Phase 3: File Path Configuration (Next Session)
### Phase 4: Magic Numbers (Next Session)
### Phase 5: Docker Parameterization (Next Session)
### Phase 6: Test Updates (Next Session)
### Phase 7: Validation & Documentation (Next Session)

---

## Reproducibility Guide

### Running the Analysis Again

```bash
# 1. Update analysis scripts if needed
cd scripts/analysis

# 2. Run both analyses
python3 analyze_config_usage.py --repo-root ../.. --output-dir ../../docs/analysis
./find_hardcoded_values.sh ../../docs/analysis

# 3. Review generated reports
ls -lh ../../docs/analysis/
cat ../../docs/analysis/config_analysis_report.md
cat ../../docs/analysis/hardcoded_summary.md

# 4. Compare with previous results
git diff docs/analysis/
```

### Customizing the Analysis

**Add New Pattern** (find_hardcoded_values.sh):
```bash
# In the PATTERNS array:
["new_pattern"]='regex_here'
```

**Extend Python Analysis** (analyze_config_usage.py):
```python
# Add new regex pattern in analyze_go_files():
patterns = {
    'new_pattern': re.compile(r'your_regex_here'),
}
```

---

## Next Steps

1. ✅ Complete Phase 1 (URL/Port Configuration)
2. ✅ Complete Phase 2 (Timeout Configuration)
3. ⏳ Validate changes with integration tests
4. ⏳ Document migration guide for existing deployments
5. ⏳ Create configuration validation function
6. ⏳ Update CI/CD to use new config variables

---

## References

- [Viper Documentation](https://github.com/spigot/viper)
- [12-Factor App Config](https://12factor.net/config)
- [Go Best Practices](https://go.dev/doc/effective_go)
- Analysis scripts: `scripts/analysis/`
- Configuration code: `pkg/config/`
- Environment example: `.env.example`
