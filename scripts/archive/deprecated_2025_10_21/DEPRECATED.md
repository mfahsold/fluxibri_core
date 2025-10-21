---
title: "Deprecated Code Archive - October 21, 2025"
summary: "Mapping of deprecated functions and patterns replaced by LocalAI/Ollama multi-backend architecture"
updated: 2025-10-21
---

# Deprecated Code Archive - October 21, 2025

**Context**: LocalAI/Ollama multi-backend integration completed. Old single-backend patterns archived.

---

## Deprecated Functions & Patterns

### 1. `migrate_legacy_model_paths()` - KEEP (Still Needed)

**Location**: `scripts/quickstart/prepare.sh:581-596`

**Status**: ⚠️ **KEEP** - Still needed for users upgrading from TinyLlama to Gemma defaults

**Reason**: Handles migration path for existing installations, not yet safe to remove

**Action**: None (keep as-is until 2026-Q1 migration window closes)

---

### 2. `sync_env_local_to_compose()` - REMOVED

**Original Location**: `scripts/quickstart/prepare.sh` (removed in previous refactor)

**Status**: ✅ **ALREADY REMOVED**

**Reason**: Docker Compose now reads `.env` and `.env.local` directly from repo root (DRY principle)

**Replacement**: Direct `env_file:` directive in `docker-compose.yml`:
```yaml
services:
  orchestrator:
    env_file:
      - ../../.env
      - ../../.env.local
```

**Reference**: See `COMPLETION_REPORT_ENVCOMPOSE_DRY.md`

---

### 3. Single Backend Assumption - DEPRECATED

**Pattern**: Old code assumed only `llama.cpp` backend existed

**Examples**:
- `FLUXIBRI_BACKEND=llama.cpp` (hardcoded default)
- No validation for LocalAI/Ollama model configurations
- No health checks for additional backends

**Replacement**: Multi-backend validation in `prepare.sh`:
- `maybe_pull_localai_models()` (lines 1013-1042)
- `maybe_pull_ollama_models()` (lines 1044-1075)
- `validate_backend_registry()` (lines 1077-1119)
- `validate_localai_ollama_backends()` (lines 1307-1344)

---

### 4. Hardcoded Registry Paths - DEPRECATED

**Old Pattern**: Scattered hardcoded `localhost:5000` references

**Examples**:
```bash
# OLD (bad)
curl -sf "http://localhost:5000/v2/_catalog"

# NEW (good)
local registry
registry="$(qs_viper_registry)"
curl -sf "http://${registry}/v2/_catalog"
```

**Replacement**: Centralized Viper-based config access via `qs_viper_registry()`

**Reference**: See `scripts/quickstart/viper_bridge.sh`

---

### 5. Manual `.env.compose` Generation - REPLACED

**Old Pattern**: Bash script manually wrote `.env.compose` with string concatenation

**Example** (removed code):
```bash
# DEPRECATED (removed ~2025-10-15)
cat > deploy/compose/.env.compose <<EOF
REGISTRY=${REGISTRY}
TAG=${TAG}
FLUXIBRI_BACKEND=${FLUXIBRI_BACKEND}
EOF
```

**Replacement**: DRY helper `envcompose-helper` (Go binary wrapping `pkg/envcompose`)

**Location**: `cmd/envcompose-helper/main.go`

**Benefits**:
- Single source of truth (Go code)
- Type-safe
- Tested
- No shell quoting bugs

---

## Non-Deprecated Legacy Functions (Keep)

### 1. `migrate_legacy_model_paths()` - KEEP

**Reason**: Active migration path for TinyLlama → Gemma users

**Removal Date**: 2026-Q1 (after migration window)

---

### 2. `ensure_tls_bundle()` - KEEP

**Reason**: Core security feature, not replaced

**Status**: Active, well-tested

---

### 3. `ensure_hf_token_env()` - KEEP

**Reason**: Core authentication, not replaced

**Status**: Active, well-tested

---

## Archived Code Snippets

### Example: Old Single-Backend Model Check (Hypothetical)

```bash
# DEPRECATED - Removed 2025-10-21
# Replaced by: maybe_pull_localai_models() + maybe_pull_ollama_models()

check_llama_cpp_models_only() {
  # This assumed only llama.cpp backend existed
  local model_path="${SMALL_MODEL_PATH:-}"
  if [[ ! -f "$model_path" ]]; then
    flux_log_error "Model not found: $model_path"
    return 1
  fi
}
```

**Replacement**: Multi-backend validation handles llama.cpp, LocalAI, Ollama separately

---

## Migration Guide for Developers

### If you see code referencing deprecated patterns:

1. **Hardcoded `localhost:5000`**:
   - Replace with: `registry="$(qs_viper_registry)"`

2. **Single backend assumptions**:
   - Add conditional checks: `if [[ "${LOCALAI_ENABLED:-0}" == "1" ]]; then`

3. **Manual `.env.compose` writes**:
   - Use: `./envcompose-helper -registry <REG> -tag <TAG> -backend <BACKEND>`

4. **Legacy model path migrations**:
   - Check if user has old TinyLlama configs
   - Defer to `migrate_legacy_model_paths()` function

---

## Testing Deprecated Code Removal

**Before removing any deprecated function**:

1. Search codebase for all callers: `grep -r "function_name" scripts/`
2. Check if function is called in CI/CD: `grep -r "function_name" .github/workflows/`
3. Verify no user-facing docs reference it: `grep -r "function_name" docs/`
4. Add deprecation notice with removal date
5. Wait at least 1 release cycle before removal

**Example deprecation notice**:
```bash
# DEPRECATED (2025-10-21): This function will be removed in 2026-Q1
# Use new_function_name() instead
# See: scripts/archive/deprecated_2025_10_21/DEPRECATED.md
old_function_name() {
  flux_log_warn "old_function_name() is deprecated, use new_function_name()"
  new_function_name "$@"
}
```

---

## References

- LocalAI/Ollama Integration: See Tasks #1-9 CHANGELOG entries
- DRY Refactor: `COMPLETION_REPORT_ENVCOMPOSE_DRY.md`
- Multi-Backend Architecture: `docs/technical/architecture/Multi_Backend_Strategy.md`
- Gap Analysis: `ANALYSIS_quickstart_localai_ollama_gaps.md`
