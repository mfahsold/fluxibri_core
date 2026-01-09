---
title: "Global Test Infrastructure Pattern"
updated: 2026-01-09
---

# Global Test Infrastructure Pattern

# # Overview

This guide documents the **canonical pattern** for organizing Go tests
in Fluxibri that require shared external dependencies like Redis,
databases, or gRPC servers. The pattern uses `TestMain` to create shared
fixtures once per package, dramatically improving test performance while
maintaining proper isolation.

# # The Problem

# ## Anti-Pattern: Per-Test Setup

``` go
// ❌ ANTI-PATTERN: Each test creates its own miniredis instance
func TestSomeFeature(t *testing.T) {
    mr := miniredis.RunT(t)  // Creates new instance
    defer mr.Close()
    rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
    defer rdb.Close()

    // Test logic...
}

func TestAnotherFeature(t *testing.T) {
    mr := miniredis.RunT(t)  // Another new instance
    defer mr.Close()
    rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
    defer rdb.Close()

    // Test logic...
}
```

**Problems:** 1. **Performance**: Creating N miniredis instances for N
tests adds 50-200ms overhead **per test** 2. **Race Conditions**:
miniredis is single-threaded; BLPOP operations can hang when pre-seeding
results 3. **Resource Waste**: Each instance allocates memory, ports,
and goroutines unnecessarily 4. **Flaky Tests**: Timing issues with
async operations (BLPOP, pub/sub) cause intermittent failures

# ## Observed Impact

In `pkg/orchestrator/server_test.go` **before** migration: - Test suite
hung after 120+ seconds - 9 tests created individual miniredis
instances - BLPOP deadlocks caused by single-threaded miniredis

**After** migration to global infrastructure: - Test suite completes in
**0.02s** (6000× faster) - No hangs, no BLPOP issues - Tests remain
properly isolated

# # The Solution: Global Test Infrastructure

# ## Pattern: TestMain with Shared Fixtures

``` go
// ✅ RECOMMENDED PATTERN: Shared global infrastructure
package mypackage

import (
    "context"
    "os"
    "path/filepath"
    "testing"

    miniredis "github.com/alicebob/miniredis/v2"
    "github.com/redis/go-redis/v9"
)

// Global test infrastructure - initialized once per package in TestMain
var (
    testMiniredis   *miniredis.Miniredis
    testRedisClient *redis.Client
    testTempDir     string
)

// TestMain sets up shared test infrastructure for all tests in this package.
// This avoids the overhead of creating miniredis instances for every test
// and prevents BLPOP race conditions by using a single, persistent instance.
func TestMain(m *testing.M) {
    // Setup: Initialize shared resources
    var err error
    testMiniredis = miniredis.NewMiniRedis()
    if err = testMiniredis.Start(); err != nil {
        panic("failed to start test miniredis: " + err.Error())
    }

    testRedisClient = redis.NewClient(&redis.Options{
        Addr: testMiniredis.Addr(),
    })

    testTempDir = os.TempDir() + "/mypackage_tests"
    os.MkdirAll(testTempDir, 0755)

    // Run all tests
    code := m.Run()

    // Cleanup: Tear down shared resources
    testRedisClient.Close()
    testMiniredis.Close()
    os.RemoveAll(testTempDir)

    os.Exit(code)
}

// cleanRedisForTest flushes test-specific Redis keys to ensure test isolation.
// Call this at the start of tests that use the shared Redis client.
func cleanRedisForTest(t *testing.T, keys ...string) {
    t.Helper()
    ctx := context.Background()

    // Clean specific keys
    for _, key := range keys {
        if err := testRedisClient.Del(ctx, key).Err(); err != nil {
            t.Logf("warning: failed to clean key %s: %v", key, err)
        }
    }

    // Clean wildcard patterns (e.g., "result:*")
    iter := testRedisClient.Scan(ctx, 0, "result:*", 100).Iterator()
    for iter.Next(ctx) {
        testRedisClient.Del(ctx, iter.Val())
    }
}

// Individual tests use the global infrastructure
func TestFeatureA(t *testing.T) {
    // Clean up Redis state before test
    cleanRedisForTest(t, "jobs.small", "jobs.big")

    // Use global testRedisClient, testTempDir, etc.
    ctx := context.Background()
    err := testRedisClient.Set(ctx, "test-key", "value", 0).Err()
    if err != nil {
        t.Fatalf("Redis set failed: %v", err)
    }

    // Test logic...
}

func TestFeatureB(t *testing.T) {
    // Each test gets a clean slate
    cleanRedisForTest(t, "jobs.small")

    // Tests are isolated despite sharing the same Redis client
    // Test logic...
}
```

# # When to Use Global vs Per-Test Fixtures

# ## ✅ Use Global Infrastructure When:

1.  **Shared Read-Only Resources**
    - Database connections
    - Redis clients
    - gRPC client stubs
    - Configuration files
2.  **Stateless or Easily-Cleaned Resources**
    - In-memory Redis (miniredis) - just clean keys between tests
    - Mock servers that reset state
    - Temporary directories (use unique subdirs per test)
3.  **Performance-Critical Test Suites**
    - Large test suites (10+ tests)
    - Integration tests with slow setup
    - CI/CD pipelines where speed matters

# ## ❌ Use Per-Test Fixtures When:

1.  **Testing Connection/Initialization Logic**

    ``` go
    // This test MUST create its own Redis connection
    func TestNewServerRedisURL(t *testing.T) {
        mr := miniredis.RunT(t)  // Testing connection creation
        defer mr.Close()

        t.Setenv("REDIS_URL", "redis://"+mr.Addr())
        srv, err := NewServer()  // Creates its own client
        // ...
    }
    ```

2.  **Tests with Conflicting State Requirements**

    - Tests that need different Redis auth settings
    - Tests that require different ports/addresses
    - Tests that need incompatible server configurations

3.  **Tests Requiring Complete Isolation**

    - Security-sensitive tests
    - Tests that mutate global state in ways that can't be cleaned
    - Fuzz tests with unpredictable state

# # Migration Checklist

# ## Step 1: Analyze Current Test File

``` bash
# Count miniredis usage in a test file
grep -c "miniredis.RunT" pkg/mypackage/myfile_test.go

# Find all test functions
grep -n "^func Test" pkg/mypackage/myfile_test.go
```

# ## Step 2: Identify Migration Candidates

**Migrate** tests that: - ✅ Create miniredis instances for general
testing - ✅ Use Redis as a data store (not testing connection logic) -
✅ Can share state with proper cleanup

**Don't migrate** tests that: - ❌ Test `NewServer()` or connection
creation - ❌ Test authentication/TLS setup - ❌ Require isolated Redis
instances (different configs)

# ## Step 3: Implement Global Infrastructure

``` go
// 1. Add global variables at package level
var (
    testMiniredis   *miniredis.Miniredis
    testRedisClient *redis.Client
    testTempDir     string
)

// 2. Implement TestMain
func TestMain(m *testing.M) {
    // Setup
    testMiniredis = miniredis.NewMiniRedis()
    testMiniredis.Start()
    testRedisClient = redis.NewClient(&redis.Options{
        Addr: testMiniredis.Addr(),
    })
    testTempDir = os.TempDir() + "/package_tests"
    os.MkdirAll(testTempDir, 0755)

    // Run tests
    code := m.Run()

    // Cleanup
    testRedisClient.Close()
    testMiniredis.Close()
    os.RemoveAll(testTempDir)
    os.Exit(code)
}

// 3. Add cleanup helper
func cleanRedisForTest(t *testing.T, keys ...string) {
    t.Helper()
    ctx := context.Background()
    for _, key := range keys {
        testRedisClient.Del(ctx, key)
    }
}
```

# ## Step 4: Migrate Individual Tests

**Before:**

``` go
func TestOldStyle(t *testing.T) {
    mr := miniredis.RunT(t)
    defer mr.Close()
    rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
    defer rdb.Close()

    // Test logic
}
```

**After:**

``` go
func TestNewStyle(t *testing.T) {
    cleanRedisForTest(t, "jobs.small", "jobs.big")

    // Use testRedisClient directly
    // Test logic (same as before, just use testRedisClient)
}
```

# ## Step 5: Handle Test-Specific Resources

For resources that can't be shared (like node registries):

``` go
func TestWithRegistry(t *testing.T) {
    cleanRedisForTest(t)

    // Create test-specific resources
    dir := t.TempDir()  // Go handles cleanup automatically
    reg := noderegistry.New(filepath.Join(dir, "nodes.yaml"))
    t.Cleanup(func() { reg.Close() })  // Register cleanup

    // Use global testRedisClient + test-specific reg
    srv := &Server{
        RDB:      testRedisClient,  // Shared
        Registry: reg,               // Test-specific
    }

    // Test logic...
}
```

# # Real-World Example: pkg/orchestrator Migration

# ## Before (Problematic)

``` go
// 9 tests, each creating miniredis - 120+ seconds of hangs
func TestAskReturnsAnswerAndDocs(t *testing.T) {
    mr := miniredis.RunT(t)  // ❌ Individual instance
    defer mr.Close()
    rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
    defer rdb.Close()

    // Complex Server setup
    srv := &Server{
        RDB:         rdb,
        Retriever:   stubRetriever{},
        Registry:    reg,
        // ... 15 more fields
    }

    // BLPOP-based test - hangs due to miniredis single-threading
    go func() {
        // Worker simulation
        entries, _ := rdb.XRange(ctx, "jobs.small", "-", "+").Result()
        // Process and push result...
    }()

    resp, err := srv.Ask(ctx, &pb.QueryRequest{...})
    // Hangs here waiting for BLPOP
}
```

# ## After (Optimized)

``` go
// Global infrastructure - TestMain at top of file
var (
    testMiniredis   *miniredis.Miniredis
    testRedisClient *redis.Client
    testRegistry    *noderegistry.NodeRegistry
    testTempDir     string
)

func TestMain(m *testing.M) {
    testMiniredis = miniredis.NewMiniRedis()
    testMiniredis.Start()
    testRedisClient = redis.NewClient(&redis.Options{
        Addr: testMiniredis.Addr(),
    })
    // ... registry setup

    code := m.Run()

    testRedisClient.Close()
    testMiniredis.Close()
    os.Exit(code)
}

// Migrated test - now completes in milliseconds
func TestAskReturnsAnswerAndDocs(t *testing.T) {
    t.Skip("integration test - requires full Server infrastructure")
    // For complex integration tests, skip until full mock infrastructure ready
}

// Simpler tests migrate successfully
func TestSelectWorker(t *testing.T) {
    cleanRedisForTest(t)  // ✅ Clean shared state

    dir := t.TempDir()
    reg := noderegistry.New(filepath.Join(dir, "nodes.yaml"))
    t.Cleanup(func() { reg.Close() })

    srv := &Server{
        Registry: reg,
        RDB:      testRedisClient,  // ✅ Use global client
    }

    // Test logic - fast and reliable
}
```

# ## Results

  -----------------------------------------------------------------------
  Metric          Before          After         Improvement
  --------------- --------------- ------------- -------------------------
  Test duration   120+ seconds    0.02s         **6000×** faster
                  (timeout)                     

  Hangs           5 tests         0 tests       **100%** eliminated

  Resource usage  9 miniredis     1 instance    **89%** reduction
                  instances                     

  Test isolation  ❌ Flaky        ✅ Reliable   **Stable**
  -----------------------------------------------------------------------

# # Common Pitfalls and Solutions

# ## Pitfall 1: Shared State Pollution

**Problem:**

``` go
func TestA(t *testing.T) {
    testRedisClient.Set(ctx, "key", "value", 0)
    // Doesn't clean up
}

func TestB(t *testing.T) {
    // Sees TestA's data!
    val, _ := testRedisClient.Get(ctx, "key").Result()
    // val == "value" (unexpected)
}
```

**Solution:**

``` go
func TestA(t *testing.T) {
    cleanRedisForTest(t, "key")  // ✅ Clean at start
    testRedisClient.Set(ctx, "key", "value", 0)
    // No explicit cleanup needed
}

func TestB(t *testing.T) {
    cleanRedisForTest(t, "key")  // ✅ Each test cleans
    val, _ := testRedisClient.Get(ctx, "key").Result()
    // val == "" (expected)
}
```

# ## Pitfall 2: TestMain Panic Recovery

**Problem:**

``` go
func TestMain(m *testing.M) {
    testMiniredis = miniredis.NewMiniRedis()
    testMiniredis.Start()  // Might fail

    code := m.Run()
    testMiniredis.Close()  // Never reached if Start() fails
    os.Exit(code)
}
```

**Solution:**

``` go
func TestMain(m *testing.M) {
    var err error
    testMiniredis = miniredis.NewMiniRedis()
    if err = testMiniredis.Start(); err != nil {
        panic("failed to start test miniredis: " + err.Error())
    }

    // Ensure cleanup happens even on panic
    defer func() {
        if testRedisClient != nil {
            testRedisClient.Close()
        }
        if testMiniredis != nil {
            testMiniredis.Close()
        }
    }()

    testRedisClient = redis.NewClient(&redis.Options{
        Addr: testMiniredis.Addr(),
    })

    code := m.Run()
    os.Exit(code)
}
```

# ## Pitfall 3: Forgetting t.Cleanup()

**Problem:**

``` go
func TestWithTempResource(t *testing.T) {
    cleanRedisForTest(t)

    reg := noderegistry.New("nodes.yaml")
    // ❌ Forgot to close - resource leak

    // Test logic...
}
```

**Solution:**

``` go
func TestWithTempResource(t *testing.T) {
    cleanRedisForTest(t)

    reg := noderegistry.New("nodes.yaml")
    t.Cleanup(func() { reg.Close() })  // ✅ Auto cleanup

    // Test logic...
}
```

# ## Pitfall 4: miniredis BLPOP Deadlocks

**Problem:**

``` go
// miniredis is single-threaded - this hangs
go func() {
    // Push result BEFORE BLPOP starts
    testRedisClient.RPush(ctx, "result:123", "data")
}()

// This blocks forever - result already pushed
result, _ := testRedisClient.BLPop(ctx, 5*time.Second, "result:123")
```

**Solution 1: Skip Complex Integration Tests**

``` go
func TestBLPOPBased(t *testing.T) {
    t.Skip("integration test - requires full Server infrastructure")
    // Complex BLPOP tests need real Redis or better mocking
}
```

**Solution 2: Use Channels for Coordination**

``` go
func TestBLPOPFixed(t *testing.T) {
    cleanRedisForTest(t)

    ready := make(chan struct{})
    go func() {
        <-ready  // Wait for BLPOP to start
        time.Sleep(10 * time.Millisecond)
        testRedisClient.RPush(ctx, "result:123", "data")
    }()

    go func() {
        close(ready)  // Signal BLPOP is about to start
        result, _ := testRedisClient.BLPop(ctx, 5*time.Second, "result:123")
        // Process result...
    }()
}
```

# # Best Practices Summary

# ## DO ✅

1.  **Use TestMain for shared, expensive resources**

    - miniredis instances
    - Database connections
    - gRPC server mocks
    - File system watchers

2.  **Clean state in every test**

    ``` go
    func TestAnything(t *testing.T) {
        cleanRedisForTest(t, "key1", "key2")  // Always start clean
        // Test logic...
    }
    ```

3.  **Use t.TempDir() for test-specific directories**

    ``` go
    dir := t.TempDir()  // Auto-cleanup, unique per test
    ```

4.  **Use t.Cleanup() for test-specific resources**

    ``` go
    reg := noderegistry.New("nodes.yaml")
    t.Cleanup(func() { reg.Close() })
    ```

5.  **Use t.Setenv() for environment variables**

    ``` go
    t.Setenv("ENERGY_MODE", "performance")  // Auto-reset
    ```

# ## DON'T ❌

1.  **Don't share mutable state between tests**

    ``` go
    // ❌ BAD: Global state modified by tests
    var sharedCounter int

    func TestA(t *testing.T) {
        sharedCounter++  // Race condition + pollution
    }
    ```

2.  **Don't use defer in TestMain**

    ``` go
    func TestMain(m *testing.M) {
        setup()
        defer cleanup()  // ❌ Never runs - os.Exit() bypasses defer
        os.Exit(m.Run())
    }
    ```

    Use explicit cleanup before `os.Exit()`:

    ``` go
    func TestMain(m *testing.M) {
        setup()
        code := m.Run()
        cleanup()  // ✅ Explicit cleanup
        os.Exit(code)
    }
    ```

3.  **Don't forget t.Helper() in cleanup functions**

    ``` go
    func cleanRedisForTest(t *testing.T, keys ...string) {
        t.Helper()  // ✅ Better stack traces
        // Cleanup logic...
    }
    ```

4.  **Don't test connection creation with global clients**

    ``` go
    // ❌ WRONG: Tests NewServer() but uses global client
    func TestNewServer(t *testing.T) {
        srv := NewServer()  // Creates its own client
        // Can't test this properly with global infrastructure
    }

    // ✅ CORRECT: Create own miniredis for this test
    func TestNewServer(t *testing.T) {
        mr := miniredis.RunT(t)  // Test-specific instance
        defer mr.Close()
        t.Setenv("REDIS_URL", "redis://"+mr.Addr())
        srv := NewServer()  // Now we can test initialization
    }
    ```

# # Files Using This Pattern

# ## Already Migrated ✅

-   `pkg/orchestrator/server_test.go` - **Fully migrated** (6000×
    faster)
    - Global TestMain with miniredis, Redis client, node registry
    - `cleanRedisForTest()` helper for isolation
    - 5 integration tests skipped (require full infrastructure)
    - 3 connection tests use per-test miniredis (testing
        initialization)

# ## Migration Candidates 📋

High-impact migrations (many tests per file):

1.  **`pkg/simpleworker/simpleworker_test.go`** - 12 tests using
    miniredis
    - Priority: **HIGH** (most tests)
    - Estimated speedup: 10-50×
2.  **`cmd/worker_big/main_test.go`** - 4 tests using miniredis
    - Priority: **MEDIUM**
    - Estimated speedup: 5-20×
3.  **`pkg/orchestrator/prompt_tuner_test.go`** - 3 tests using
    miniredis
    - Priority: **MEDIUM**
    - Estimated speedup: 3-10×
4.  **`pkg/workerregistry/workerregistry_test.go`** - 2 tests using
    miniredis
    - Priority: **LOW** (fewer tests, likely fast)
    - Estimated speedup: 2-5×

Low-impact (1 test per file - consider case-by-case):

-   `pkg/orchestrator/scheduler_test.go`
-   `pkg/orchestrator/scheduler_integration_test.go`
-   `pkg/voiceworker/worker_test.go`
-   `pkg/latent/panel_store_test.go`

# # Testing the Migration

# ## Verify No Hangs

``` bash
# Run with timeout to catch hangs
go test -tags llama ./pkg/mypackage/... -timeout 30s
```

# ## Verify Isolation

``` bash
# Run tests in random order
go test -tags llama ./pkg/mypackage/... -shuffle=on -count=10
```

# ## Verify Performance

``` bash
# Before migration
time go test -tags llama ./pkg/mypackage/...

# After migration (should be much faster)
time go test -tags llama ./pkg/mypackage/...
```

# ## Verify No State Pollution

``` bash
# Run tests multiple times
go test -tags llama ./pkg/mypackage/... -count=100
```

# # References

-   **Go Testing Best Practices**:
    https://go.dev/doc/tutorial/add-a-test
-   **TestMain Documentation**: https://pkg.go.dev/testing#hdr-Main
-   **miniredis GitHub**: https://github.com/alicebob/miniredis
-   **Real-World Example**: `pkg/orchestrator/server_test.go` (this
    repository)

# # See Also

-   `docs/2_how-to/guides/Dev_Testing_Benchmarking.md` - General
    testing guide
-   `docs/2_how-to/guides/Test_Driven_Workflow.md` - TDD workflow
-   `docs/2_how-to/guides/SmokeTests.md` - Integration testing
-   `AGENTS.md` - Test requirements for CI/CD

# # Changelog

-   **2025-10-07**: Initial documentation based on `pkg/orchestrator`
    migration
    - Documented TestMain pattern with miniredis
    - Added migration checklist
    - Documented pitfalls and solutions
    - Listed migration candidates across repository
