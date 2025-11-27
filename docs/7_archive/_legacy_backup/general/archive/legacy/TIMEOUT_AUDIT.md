# Timeout Hardcoded Values Audit

# # Critical Bug Fixed ✅

**File**: `pkg/orchestrator/timeout_config.go` **Line**: 146 **Issue**:
`calculateTimeout()` was NOT adding the `coldStartSec` penalty
**Impact**: Workers timing out 40 seconds earlier than expected **Fix**:
Added `+ float64(coldStartSec)` to timeout calculation **Status**: ✅
FIXED

# # Hardcoded Timeouts Requiring Viper Migration

# ## Priority 1: Worker/Service Timeouts (Critical Path)

These affect user-facing query performance:

1.  **Latent Reasoner Timeout** (`parallel_orchestrator.go:408`)
    - Current: `30*time.Second` (hardcoded)
    - Should be:
        `config.GetDurationWithFallback("LATENT_REASONER_TIMEOUT", 30*time.Second)`
    - Impact: Latent reasoning may timeout too early on slow systems

# ## Priority 2: Internal Service Timeouts (Stability)

These affect service-to-service communication:

2.  **Retriever Dial Timeout** (`server.go:378`)
    - Current: `15*time.Second` (hardcoded)
    - Should be:
        `config.GetDurationWithFallback("RETRIEVER_DIAL_TIMEOUT", 15*time.Second)`
    - Impact: Retriever connection may fail on slow networks
3.  **Latent Service Connection** (`server.go:455`)
    - Current: `5*time.Second` (hardcoded)
    - Should be:
        `config.GetDurationWithFallback("LATENT_SERVICE_CONNECT_TIMEOUT", 5*time.Second)`
    - Impact: Latent service connection may timeout prematurely
4.  **Health Check HTTP Client** (`server.go:2148`)
    - Current: `3*time.Second` (hardcoded)
    - Should be:
        `config.GetDurationWithFallback("HEALTH_CHECK_TIMEOUT", 3*time.Second)`
    - Impact: Health checks may fail on busy systems
5.  **Redis Job Enqueue** (`server.go:3443`)
    - Current: `5*time.Second` (hardcoded)
    - Should be:
        `config.GetDurationWithFallback("REDIS_ENQUEUE_TIMEOUT", 5*time.Second)`
    - Impact: Job enqueue may fail on slow Redis
6.  **Scheduler Heartbeat** (`scheduler.go:177`)
    - Current: `2*time.Second` (hardcoded)
    - Should be:
        `config.GetDurationWithFallback("SCHEDULER_HEARTBEAT_TIMEOUT", 2*time.Second)`
    - Impact: Worker heartbeats may fail on network latency

# ## Priority 3: Graceful Shutdown Timeouts (Operational)

These affect service lifecycle:

7.  **Context Export Timeout** (`server.go:2477`)
    - Current: `2*time.Second` (hardcoded)
    - Should be:
        `config.GetDurationWithFallback("CONTEXT_EXPORT_TIMEOUT", 2*time.Second)`
    - Impact: Context export may be interrupted prematurely
8.  **Context Build Timeout** (`server.go:2515`)
    - Current: `2*time.Second` (hardcoded)
    - Should be:
        `config.GetDurationWithFallback("CONTEXT_BUILD_TIMEOUT", 2*time.Second)`
    - Impact: Context building may timeout on large documents
9.  **Deadline Check Threshold** (`server.go:2740`)
    - Current: `2*time.Second` (hardcoded)
    - Should be:
        `config.GetDurationWithFallback("DEADLINE_CHECK_THRESHOLD", 2*time.Second)`
    - Impact: Pre-deadline abort logic may be too aggressive

# ## Priority 4: Fallback Values (Defaults)

These are reasonable defaults but should still use Viper:

10. **Unknown Complexity Fallback** (`timeout_config.go:157`)
    - Current: `2 * time.Minute` (hardcoded)
    - Should be:
        `config.GetDurationWithFallback("TIMEOUT_FALLBACK", 2*time.Minute)`
    - Impact: Unknown query types may timeout too early or too late
11. **Health TTL** (`health.go:71`)
    - Current: `45 * time.Second` (hardcoded)
    - Should be:
        `config.GetDurationWithFallback("HEALTH_CHECK_TTL", 45*time.Second)`
    - Impact: Health check cache duration not configurable

# # Recommended Implementation Pattern (DRY/KISS)

# ## Step 1: Add helper to pkg/config/config.go

``` go
// GetDurationWithFallback returns a duration from Viper with a default fallback.
// Supports both integer (seconds) and duration string formats.
// Examples: "30", "30s", "1m30s", "1h"
func GetDurationWithFallback(key string, fallback time.Duration) time.Duration {
    if viper.IsSet(key) {
        // Try as duration string first (e.g., "30s", "1m30s")
        if d := viper.GetDuration(key); d > 0 {
            return d
        }
        // Fallback to seconds integer (e.g., 30)
        if sec := viper.GetInt(key); sec > 0 {
            return time.Duration(sec) * time.Second
        }
    }
    return fallback
}
```

# ## Step 2: Use in orchestrator code

``` go
// Before (hardcoded)
latentCtx, cancel := context.WithTimeout(ctx, 30*time.Second)

// After (Viper-based)
timeout := config.GetDurationWithFallback("LATENT_REASONER_TIMEOUT", 30*time.Second)
latentCtx, cancel := context.WithTimeout(ctx, timeout)
```

# ## Step 3: Document in .env.example

``` bash
# Latent reasoning timeout (default: 30s)
LATENT_REASONER_TIMEOUT=30s

# Retriever dial timeout (default: 15s)
RETRIEVER_DIAL_TIMEOUT=15s
```

# # Testing Strategy

1.  **Unit tests**: Verify `GetDurationWithFallback()` handles various
    formats
2.  **Integration tests**: Test with overridden values in `.env.local`
3.  **Regression tests**: Ensure default behavior unchanged when no
    override

# # Migration Priority

1.  ✅ **CRITICAL**: Fix `calculateTimeout()` cold start bug (DONE)
2.  🟡 **HIGH**: Migrate worker/service timeouts (Priority 1)
3.  🟢 **MEDIUM**: Migrate internal service timeouts (Priority 2)
4.  🔵 **LOW**: Migrate graceful shutdown and fallbacks (Priority 3-4)

# # Related Issues

-   Original issue: Confidence calculation display bug (FIXED)
-   New issue: Worker timeout too aggressive due to missing cold start
    penalty (FIXED)
-   Follow-up: Migrate all hardcoded timeouts to Viper (IN PROGRESS)
