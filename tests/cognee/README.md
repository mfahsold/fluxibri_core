# Cognee Test Suite

Comprehensive testing for Cognee GraphRAG integration.

## Overview

This directory contains tests to validate:
- Service health and availability
- Multi-user mode data isolation
- Graph visualization functionality
- MCP integration

## Test Files

### 1. Smoke Tests (`test_cognee_smoke.sh`)

Quick validation that all Cognee services are operational.

**What it tests:**
- Cognee MCP health endpoint
- Graph Visualizer health endpoint
- Docker container status
- Multi-user mode configuration
- LiteLLM integration
- Data volume persistence
- Inter-service network connectivity

**Usage:**
```bash
./test_cognee_smoke.sh
```

**Expected output:**
```
[INFO] ✓ Cognee MCP is healthy
[INFO] ✓ Graph Visualizer is healthy
[INFO] ✓ cognee-mcp container is running
[INFO] ✓ cognee-graph-visualizer container is running
[INFO] ✓ Multi-User Mode is enabled
[INFO] ✓ LiteLLM proxy is reachable
[INFO] ✓ cognee-data volume exists
[INFO] ✓ Graph Visualizer can reach Cognee MCP

======================================
Cognee Smoke Test Summary
======================================
Passed: 8
Failed: 0
======================================
```

### 2. Multi-User Isolation Test (`test_multi_user_isolation.py`)

Validates that Cognee's multi-user mode properly isolates user data.

**What it tests:**
- User A cannot see User B's documents
- User B cannot see User A's documents
- Each user only sees their own search results
- No cross-user data leakage

**Requirements:**
```bash
pip install httpx
```

**Usage:**
```bash
./test_multi_user_isolation.py
```

**Expected output:**
```
============================================================
Cognee Multi-User Isolation Test
============================================================

[INFO] Test 1: Checking Cognee health...
[INFO] ✓ Cognee MCP is healthy
[INFO] Test 2: Adding Alice's document...
[INFO] ✓ Added document for user test_alice: alice_secret.txt
[INFO] Test 3: Adding Bob's document...
[INFO] ✓ Added document for user test_bob: bob_secret.txt
[INFO] Test 6: Alice searches for 'confidential project'...
[INFO] ✓ Alice can see her own data (Phoenix)
[INFO] ✓ Alice cannot see Bob's data (Dragon)
[INFO] Test 7: Bob searches for 'confidential project'...
[INFO] ✓ Bob can see his own data (Dragon)
[INFO] ✓ Bob cannot see Alice's data (Phoenix)

============================================================
Test Summary
============================================================
[INFO] ✓ ALL TESTS PASSED: Multi-user isolation is working correctly!
```

## Running All Tests

### Quick Test (Smoke Tests Only)

```bash
cd /home/codeai/fluxibri_core/tests/cognee
./test_cognee_smoke.sh
```

### Full Test Suite (Smoke + Isolation)

```bash
cd /home/codeai/fluxibri_core/tests/cognee

# 1. Run smoke tests
./test_cognee_smoke.sh

# 2. Run multi-user isolation tests
./test_multi_user_isolation.py
```

### Local or Cluster Automation Integration

Run through the canonical local path or invoke from a cluster-native job:

```bash
cd tests/cognee
./test_cognee_smoke.sh
./test_multi_user_isolation.py
```

GitHub Actions is intentionally not part of the supported Fluxibri validation path.

## Prerequisites

### For Smoke Tests

- Docker Compose running with `cognee` profile
- Cognee MCP on port 8000
- Graph Visualizer on port 8001

### For Multi-User Tests

- Python 3.8+
- `httpx` library: `pip install httpx`
- Cognee MCP with `ENABLE_BACKEND_ACCESS_CONTROL=true`

## Troubleshooting

### Smoke Tests Fail

```bash
# Check Docker containers
docker compose ps

# Check logs
docker logs fluxibri-cognee-mcp
docker logs fluxibri-cognee-graph-visualizer

# Restart services
docker compose --profile cognee down
docker compose --profile cognee up -d
```

### Multi-User Tests Fail

```bash
# Check Cognee MCP logs
docker logs -f fluxibri-cognee-mcp

# Verify multi-user mode is enabled
docker exec fluxibri-cognee-mcp printenv | grep ENABLE_BACKEND_ACCESS_CONTROL
# Should output: ENABLE_BACKEND_ACCESS_CONTROL=true

# Test health endpoint manually
curl http://localhost:8000/health
```

### Network Issues

```bash
# Test internal network connectivity
docker exec fluxibri-cognee-graph-visualizer curl http://cognee-mcp:8000/health

# Check Docker network
docker network inspect fluxibri_fluxibri-local
```

## Test Coverage

| Component | Smoke Tests | Multi-User Tests |
|-----------|-------------|------------------|
| Cognee MCP Health | ✅ | ✅ |
| Graph Visualizer | ✅ | ❌ |
| Multi-User Config | ✅ | ✅ |
| Data Isolation | ❌ | ✅ |
| LiteLLM Integration | ✅ | ❌ |
| Docker Networking | ✅ | ❌ |
| Volume Persistence | ✅ | ❌ |

## Adding New Tests

### Shell Script Test (Smoke Tests)

```bash
# Add to test_cognee_smoke.sh

log_info "Test N: Your Test Name"
if curl -sf http://localhost:XXXX/endpoint > /dev/null 2>&1; then
    test_passed "Your test passed"
else
    test_failed "Your test failed"
fi
```

### Python Test (Multi-User)

```python
# Add to test_multi_user_isolation.py

async def test_new_feature():
    """Test description"""
    # Your test logic here
    return True

# Add to main test_isolation() function
log_info("\nTest N: Your Test Name...")
if await test_new_feature():
    log_info("✓ Test passed")
else:
    log_error("✗ Test failed")
```

## References

- [Cognee Multi-User Mode Documentation](https://docs.cognee.ai/core-concepts/multi-user-mode/multi-user-mode-overview)
- [Fluxibri Cognee Integration Strategy](../../docs/4_explanation/Cognee_Integration_Strategy.md)
- [Cognee Persona Validation Guide](../../docs/2_how-to/integrate/Cognee_Persona_Validation.md)
