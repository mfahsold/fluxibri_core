# Global Test Strategy

This document defines how tests are organized, executed, and maintained
across the Fluxibri Core codebase.

# # Test Pyramid

Fluxibri follows a layered testing approach:

1.  **Unit Tests**: Fast, isolated tests that verify individual
    components without external dependencies
    - Runtime: \<1s per test
    - Coverage target: 80% for critical packages, 60% for others
    - Build tag: `unit`
2.  **Integration Tests**: Tests that verify interactions between
    components
    - Runtime: \<10s per test
    - Coverage target: Key integration points must be covered
    - Build tag: `integration`
3.  **Smoke Tests**: Lightweight end-to-end tests that verify critical
    paths
    - Runtime: Can take longer to execute
    - Coverage target: All critical user flows must have smoke test
        coverage
    - Build tag: `smoke`

# # Test Execution Matrix

  --------------------------------------------------------------------------------
  Category      Local Command             CI Execution      Build Tags
  ------------- ------------------------- ----------------- ----------------------
  Unit          `make test-quick`         On every PR       `unit`, sometimes
                                                            `llama`

  Integration   `make test-integration`   On `ci:full`      `integration`,
                                          label or main     sometimes `llama`
                                          branch            

  Smoke         `make test-smoke`         On main branch    `smoke`, sometimes
                                          merge             `llama`,
                                                            `memvid_integration`
  --------------------------------------------------------------------------------

# # CGO Considerations

-   Tests requiring CGO are gated behind build tags (`llama`, `bitnet`,
    etc.)
-   Quick tests should avoid CGO dependencies when possible
-   CI handles both CGO and nocgo paths with separate workflows

# # Test Data Management

-   Static fixtures live in `testdata/` directories
-   Generated test data should use deterministic seeds
-   External dependencies (Redis, etc.) should be simulated with
    lightweight responders when possible

# # Incremental Quick Tests

Both `make test-quick` and `scripts/quickstart/test_quick.sh` now share
a stamp file (`logs/.qs_quicktests_stamp`) so they skip work when no Go
packages under `cmd/`, `pkg/`, or `tests/` changed since the last
successful run. The default mode is `changed`, which means:

-   Quickstart runs the curated package list derived from the stamp and
    mirrors the same behavior when it delegates to `make build test`.
-   Direct `make test-quick` invocations respect the stamp as well;
    override with `QUICK_TEST_FORCE=1` or switch profiles via
    `QUICKSTART_TEST_MODE=full|core` when you need a broader sweep.
-   The Fluxibri TUI (`fluxibri up → Run Unit Tests`) now delegates to
    `make test-quick` with `QUICKSTART_TEST_MODE=changed`, so you can
    launch the incremental suite without leaving the interface.

This alignment keeps local and delegated workflows consistent and
shortens edit ➝ verify cycles.

# # Test Observability

-   Test logs output to the `logs/test_*.log` directory
-   Long-running tests (\>5s) should emit progress indicators
-   Coverage reports are generated for PRs and main branch

# # Best Practices

1.  **Test Naming**:
    - Test functions should follow `Test[Subject][Scenario]` pattern
    - Subtests should use
        `t.Run("[scenario]", func(t *testing.T) { ... })`
2.  **Test Tags**:
    - All tests should be tagged with their category
    - Use `testutil.RunOnly(t, "unit", "integration")` to control
        execution
3.  **Test Coverage**:
    - Critical components must have high coverage
    - Focus on behavior coverage rather than line coverage
    - Use table-driven tests for thorough coverage of edge cases
4.  **Test Isolation**:
    - Each test should be self-contained
    - Use subtests to share setup when appropriate
    - Avoid global state that could affect other tests
5.  **CI Integration**:
    - Tests must pass with both CGO enabled and disabled
    - Include the appropriate labels in PRs (e.g., `ci:full` for heavy
        tests)

# # Test Categories in Detail

# ## Unit Tests

Unit tests verify individual functions, methods, and small components in
isolation. They should:

-   Mock or stub external dependencies
-   Run quickly (\<1 second per test)
-   Focus on business logic and edge cases
-   Use table-driven tests for comprehensive coverage

Example:

``` go
//go:build unit

func TestCalculator_Add(t *testing.T) {
    testutil.RunOnly(t, "unit")

    tests := []struct {
        name     string
        a, b, expected int
    }{
        {"positive", 2, 3, 5},
        {"negative", -1, -2, -3},
        {"zero", 0, 5, 5},
    }

    for _, tc := range tests {
        t.Run(tc.name, func(t *testing.T) {
            timer := testutil.NewTimer(t, tc.name)
            defer timer.Stop()

            result := calculator.Add(tc.a, tc.b)
            if result != tc.expected {
                t.Errorf("Add(%d, %d) = %d; want %d", tc.a, tc.b, result, tc.expected)
            }
        })
    }
}
```

# ## Integration Tests

Integration tests verify that components work together correctly. They
should:

-   Test real component interactions
-   Use lightweight test doubles for external services
-   Run in reasonable time (\<10 seconds)
-   Focus on interface contracts and data flow

Example:

``` go
//go:build integration

func TestUserService_SaveAndRetrieve(t *testing.T) {
    testutil.RunOnly(t, "integration")

    // Set up test database
    db := setupTestDB(t)
    defer db.Close()

    service := NewUserService(db)

    user := &User{Name: "Test User", Email: "test@example.com"}

    // Test save
    err := service.Save(user)
    if err != nil {
        t.Fatalf("Failed to save user: %v", err)
    }

    // Test retrieve
    retrieved, err := service.GetByID(user.ID)
    if err != nil {
        t.Fatalf("Failed to retrieve user: %v", err)
    }

    if retrieved.Name != user.Name {
        t.Errorf("Retrieved user name = %q; want %q", retrieved.Name, user.Name)
    }
}
```

# ## Smoke Tests

Smoke tests verify that the system works end-to-end with minimal setup.
They should:

-   Test complete user workflows
-   Use production-like configurations
-   Run against real external dependencies when possible
-   Catch deployment and configuration issues

Example:

``` go
//go:build smoke

func TestAPISmoke(t *testing.T) {
    testutil.RunOnly(t, "smoke")

    // Start test server
    server := setupTestServer(t)
    defer server.Close()

    client := &http.Client{Timeout: 30 * time.Second}

    // Test health endpoint
    resp, err := client.Get(server.URL + "/health")
    if err != nil {
        t.Fatalf("Health check failed: %v", err)
    }
    defer resp.Body.Close()

    if resp.StatusCode != http.StatusOK {
        t.Errorf("Health check returned status %d; want %d", resp.StatusCode, http.StatusOK)
    }

    // Test main API endpoint
    resp, err = client.Post(server.URL + "/api/v1/process", "application/json", strings.NewReader(`{"data": "test"}`))
    if err != nil {
        t.Fatalf("API call failed: %v", err)
    }
    defer resp.Body.Close()

    if resp.StatusCode != http.StatusOK {
        t.Errorf("API call returned status %d; want %d", resp.StatusCode, http.StatusOK)
    }
}
```

# # CI/CD Integration

# ## GitHub Actions Workflow

The CI pipeline runs different test categories based on triggers:

-   **Pull Requests**: Run unit tests only
-   **Main Branch**: Run all test categories
-   **Manual Dispatch**: Run full test suite with `ci:full` label

# ## Test Execution Commands

``` bash
# Quick unit tests (no CGO dependencies)
make test-quick

# Integration tests (may include CGO)
make test-integration

# Smoke tests (full system tests)
make test-smoke

# All tests
make test

# Coverage report
make cover
```

# ## Coverage Requirements

-   **Unit Tests**: Minimum 60% coverage across all packages
-   **Critical Packages**: Minimum 80% coverage
    - `pkg/config`
    - `pkg/orchestrator`
    - `pkg/retriever`
    - `pkg/warpstore`

# # Tooling

# ## Test Utilities

The `pkg/testutil` package provides common testing utilities:

-   `RunOnly(t, categories...)`: Skip tests not in specified categories
-   `RequiresCGO(t)`: Skip tests requiring CGO
-   `RequiresEnv(t, key)`: Skip tests requiring environment variables
-   `NewTimer(t, name)`: Track test execution time
-   `TestingTimeReporter`: Wrap testing.T with timing

# ## Coverage Tools

-   `scripts/coverage_report.sh`: Generate coverage reports
-   `scripts/test_timing_analyzer.sh`: Analyze slow tests
-   `scripts/test_runner.sh`: Run tests with category filtering

# # Migration Guide

See [`docs/5_development/testing/Migration_Guide.md`](Migration_Guide.md)
for instructions on migrating existing tests to this strategy.

# # Maintenance

This strategy should be reviewed quarterly and updated as the codebase
evolves. Key metrics to monitor:

-   Test execution time trends
-   Coverage percentage changes
-   Test failure rates by category
-   CI pipeline performance

# # References

-   [Go Testing Best
    Practices](https://github.com/golang/go/wiki/TableDrivenTests)
-   [Test Pyramid](https://martinfowler.com/bliki/TestPyramid.html)
-   [Testing in
    Go](https://medium.com/@matryer/5-simple-tips-and-tricks-for-writing-unit-tests-in-golang-619653f90742)
