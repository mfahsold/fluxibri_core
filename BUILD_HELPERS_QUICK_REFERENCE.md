---
title: "Build Helpers Framework - Quick Reference"
summary: "One-page reference for the unified DRY build framework"
updated: 2025-10-20
---

## Quick Reference

### Import the Framework

```bash
source scripts/lib/build_helpers.sh
```

All functions are then available in your script.

### Main Entry Point: build_retry()

```bash
build_retry "docker buildx bake ..." \
  --max-attempts 2 \
  --initial-delay 5 \
  --backoff-multiplier 2 \
  --pre-check true \
  --auto-recover true || return 1
```

**Parameters:**
- `--max-attempts N`: Number of attempts (default: 2)
- `--initial-delay N`: Delay before first retry in seconds (default: 5)
- `--backoff-multiplier N`: Multiply delay each retry (default: 2, so 5→10→20)
- `--pre-check true|false`: Run health check first (default: true)
- `--auto-recover true|false`: Auto-recover between retries (default: true)

### Health Checks

**Individual checks:**
```bash
check_docker_daemon        # Return 0 if Docker running
check_buildx_builder       # Return 0 if BuildX ready
check_registry_health      # Return 0 if registry reachable
check_buildx_cache_health  # Return 0 if cache accessible
```

**Combined check:**
```bash
check_docker_health  # Returns 0 only if ALL 4 pass
echo "Health check score: X/4"
```

### Logging

```bash
build_log_info "Starting build"        # ℹ️ 
build_log_success "Build complete"     # ✅
build_log_warn "Cache may be stale"    # ⚠️
build_log_error "Build failed"         # ❌
build_log_debug "Detailed info"        # 🐛 (only if BUILD_DEBUG=1)
```

### Recovery Functions

```bash
clean_buildx_cache    # Prune all BuildX cache
clean_docker_system   # Prune unused Docker resources
wait_for_registry_ready 30 2  # Poll registry 30 times, 2s interval
print_recovery_instructions  # Print 6 manual recovery steps
```

## Common Patterns

### Pattern 1: Simple Build with Retry

```bash
source scripts/lib/build_helpers.sh

build_retry "docker build -t myimage ." \
  --max-attempts 2 \
  --auto-recover true || {
  echo "Build failed"
  exit 1
}
```

### Pattern 2: Pre-flight Checks

```bash
source scripts/lib/build_helpers.sh

# Verify system is ready
check_docker_health || {
  build_log_error "System not ready"
  exit 1
}

# Proceed with confident build won't fail on system issues
build_retry "docker buildx bake ..." --auto-recover false
```

### Pattern 3: Custom Recovery

```bash
source scripts/lib/build_helpers.sh

# Run build with automatic cache cleanup
build_retry "go build ./cmd/cli" \
  --max-attempts 3 \
  --initial-delay 2 \
  --pre-check false \
  --auto-recover true

# If it fails, print manual steps
if [[ $? -ne 0 ]]; then
  build_log_error "Build failed after retries"
  print_recovery_instructions
  exit 1
fi
```

### Pattern 4: Health Check Before Long Operation

```bash
source scripts/lib/build_helpers.sh

# Confirm registry is ready (avoids starting 10-minute build only to fail)
if ! check_registry_health; then
  build_log_warn "Registry not ready, waiting..."
  wait_for_registry_ready 30 2 || {
    build_log_error "Registry never became ready"
    exit 1
  }
fi

# Now safe to proceed
build_retry "docker buildx bake --file docker-bake.hcl"
```

## Environment Variables

| Variable | Default | Effect |
|----------|---------|--------|
| `REGISTRY_HOST` | 127.0.0.1 | Registry host for health checks |
| `REGISTRY_PORT` | 5000 | Registry port for health checks |
| `BUILD_DEBUG` | 0 | Set to 1 for verbose debug output |

Usage:
```bash
# Enable debug output
BUILD_DEBUG=1 build_retry "docker buildx bake ..."

# Check different registry
REGISTRY_HOST=docker.io REGISTRY_PORT=443 check_registry_health
```

## Exit Codes

| Code | Meaning |
|------|---------|
| 0 | Command succeeded |
| 1 | Command failed (non-zero exit) |

All build_retry errors go to stderr with recovery instructions.

## Debugging

**Print individual check results:**
```bash
source scripts/lib/build_helpers.sh

check_docker_daemon && echo "✓ Docker OK" || echo "✗ Docker failed"
check_buildx_builder && echo "✓ BuildX OK" || echo "✗ BuildX failed"  
check_registry_health && echo "✓ Registry OK" || echo "✗ Registry failed"
check_buildx_cache_health && echo "✓ Cache OK" || echo "✗ Cache failed"
```

**Test retry mechanism locally:**
```bash
source scripts/lib/build_helpers.sh

# Will succeed on first try
build_retry "echo 'Success'" --max-attempts 1

# Will fail both attempts and print recovery
build_retry "false" --max-attempts 2

# With full debug output
BUILD_DEBUG=1 build_retry "sleep 1; echo 'Done'" --max-attempts 1
```

**Test exponential backoff:**
```bash
# 5s wait on first retry, then 10s on second
build_retry "false" \
  --max-attempts 3 \
  --initial-delay 5 \
  --backoff-multiplier 2
```

## Where It's Used

**Stack image builds:** `scripts/quickstart/build.sh` line ~598
```bash
build_retry "$build_command" \
  --max-attempts 2 \
  --initial-delay 5 \
  --backoff-multiplier 2 \
  --pre-check true \
  --auto-recover true || return 1
```

**Add to your scripts:**
```bash
# 1. Source the framework
source scripts/lib/build_helpers.sh

# 2. Use build_retry instead of inline loops
build_retry "your-command" --max-attempts 2 --auto-recover true
```

## See Also

- Full documentation: `REFACTOR_BUILD_HELPERS_DRY.md`
- Implementation: `scripts/lib/build_helpers.sh`
- Usage example: `scripts/quickstart/build.sh`
- AGENTS.md: Project standards and DRY principle
