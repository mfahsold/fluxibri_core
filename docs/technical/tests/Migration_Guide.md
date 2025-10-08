---
title: "Test Migration Guide"
summary: Instructions for migrating existing tests to the new testing strategy
updated: 2025-10-08
---

# Test Migration Guide

This document provides guidance on migrating existing tests to the new testing strategy described in [`Strategy.md`](Strategy.md).

## Migration Steps

1. **Add Build Tags**:
   - Add `//go:build unit`, `//go:build integration`, or `//go:build smoke` to each test file
   - Consider compatibility with existing build tags (e.g., `llama`, `memvid_integration`)

2. **Use Test Utilities**:
   - Add `testutil.RunOnly(t, "category")` to each test function
   - Consider adding timing utilities for longer-running tests

3. **Update Test Names**:
   - Ensure test names follow the `Test[Subject][Scenario]` pattern
   - Use descriptive subtests with `t.Run()`

4. **Organize Test Data**:
   - Move static fixtures to `testdata/` directories
   - Update references to use `testdata/` paths

5. **Add Test Documentation**:
   - Add comments describing the purpose and expected behavior of tests
   - Document any special setup or tear-down requirements

## Example Migration

### Before:

```go
package mypackage_test

import "testing"

func TestMyFunction(t *testing.T) {
    // Some test code
    result := MyFunction()
    if result != expected {
        t.Errorf("Expected %v, got %v", expected, result)
    }
}
```

### After:

```go
//go:build unit

package mypackage_test

import (
    "testing"

    "github.com/mfahsold/fluxibri_core/pkg/testutil"
)

func TestMyFunction_ReturnsExpectedResult(t *testing.T) {
    testutil.RunOnly(t, "unit")

    // Some test code
    timer := testutil.NewTimer(t, "MyFunction")
    defer timer.Stop()

    result := MyFunction()
    if result != expected {
        t.Errorf("Expected %v, got %v", expected, result)
    }
}
```

## Migration Schedule

1. **Core Packages**: Migrate unit tests in core packages first
   - `pkg/config`
   - `pkg/orchestrator`
   - `pkg/retriever`
   - `pkg/warpstore`

2. **Integration Tests**: Convert existing integration-style tests next
   - `pkg/simpleworker` integration tests
   - Redis-dependent tests
   - Cross-package interaction tests

3. **End-to-End Tests**: Finally, migrate smoke tests
   - Move appropriate tests to `tests/` directory
   - Add smoke build tags

## Validation

After migration, run the following commands to ensure tests work correctly:

```bash
# Run all unit tests
make test-quick

# Run all integration tests
make test-integration

# Run all smoke tests
make test-smoke

# Run all tests
make test
```

## Common Issues

### Build Tag Conflicts

If a test file needs multiple build tags, use the `AND` syntax:

```go
//go:build unit && llama
```

### CGO Dependencies

Tests requiring CGO should use the `RequiresCGO` helper:

```go
func TestWithCGO(t *testing.T) {
    testutil.RunOnly(t, "integration")
    testutil.RequiresCGO(t)

    // Test code that requires CGO
}
```

### Environment Variables

Tests requiring specific environment variables should use the `RequiresEnv` helper:

```go
func TestWithRedis(t *testing.T) {
    testutil.RunOnly(t, "integration")
    testutil.RequiresEnv(t, "REDIS_URL")

    // Test code that requires Redis
}
```

## Tools

### Migration Script

A helper script is available to assist with bulk migration:

```bash
# Migrate all test files in a package
scripts/migrate_tests.sh pkg/somepackage

# Dry run to see what would be changed
scripts/migrate_tests.sh --dry-run pkg/somepackage
```

### Validation Script

After migration, use the validation script to check for common issues:

```bash
scripts/validate_test_migration.sh pkg/somepackage
```

## Best Practices

1. **Start Small**: Begin with a single package and validate before proceeding
2. **Test Incrementally**: Run tests after each change to catch issues early
3. **Document Special Cases**: Note any tests that require special setup or have known limitations
4. **Update CI**: Ensure CI pipelines are updated to run the new test categories appropriately

## Support

If you encounter issues during migration:

1. Check the [Strategy.md](Strategy.md) for detailed requirements
2. Review the examples in `pkg/testutil/examples_test.go`
3. Ask in the `#testing` channel for assistance
4. File an issue if you find gaps in this guide</content>
<parameter name="filePath">/home/codeai/fluxibri_core/docs/technical/tests/Migration_Guide.md