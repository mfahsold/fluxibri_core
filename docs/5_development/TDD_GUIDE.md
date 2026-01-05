---
title: "Test-Driven Development (TDD) Guide for Fluxibri"
summary: "Test-first workflow, coverage standards, and best practices for Go code"
updated: 2026-01-05
---

# Test-Driven Development (TDD) Guide

**Philosophy:** Write tests first, then implement. Red → Green → Refactor.

---

## 🎯 TDD Workflow (3-Step Cycle)

### 1. RED - Write Failing Test
```go
// pkg/config/loader_test.go
func TestLoadConfig_MissingFile(t *testing.T) {
    t.Parallel()
    
    // Arrange
    tmpDir := t.TempDir()
    configPath := filepath.Join(tmpDir, "nonexistent.toml")
    
    // Act
    err := LoadConfig(configPath)
    
    // Assert
    if err == nil {
        t.Fatal("Expected error for missing config file, got nil")
    }
    if !strings.Contains(err.Error(), "no such file") {
        t.Errorf("Expected 'no such file' error, got: %v", err)
    }
}
```

**Run test (should FAIL):**
```bash
go test ./pkg/config -v -run TestLoadConfig_MissingFile
# Expected output: FAIL (function not implemented yet)
```

### 2. GREEN - Implement Minimal Code
```go
// pkg/config/loader.go
func LoadConfig(path string) error {
    if _, err := os.Stat(path); err != nil {
        return fmt.Errorf("config file not found: %w", err)
    }
    // Minimal implementation to pass test
    return nil
}
```

**Run test (should PASS):**
```bash
go test ./pkg/config -v -run TestLoadConfig_MissingFile
# Expected output: PASS
```

### 3. REFACTOR - Improve Code Quality
```go
// pkg/config/loader.go (refactored)
func LoadConfig(path string) (*Config, error) {
    // Validate path exists
    if err := validatePath(path); err != nil {
        return nil, fmt.Errorf("config validation: %w", err)
    }
    
    // Read file
    data, err := os.ReadFile(path)
    if err != nil {
        return nil, fmt.Errorf("read config: %w", err)
    }
    
    // Parse config
    cfg := &Config{}
    if err := toml.Unmarshal(data, cfg); err != nil {
        return nil, fmt.Errorf("parse config: %w", err)
    }
    
    return cfg, nil
}

func validatePath(path string) error {
    info, err := os.Stat(path)
    if err != nil {
        return fmt.Errorf("path check: %w", err)
    }
    if info.IsDir() {
        return fmt.Errorf("path is directory, not file: %s", path)
    }
    return nil
}
```

**Run ALL tests (ensure refactoring didn't break anything):**
```bash
go test ./pkg/config -v
# Expected output: All tests PASS
```

---

## 📊 Test Coverage Standards

### Minimum Requirements (MANDATORY)
- **Overall Coverage:** 80%+ across all packages
- **Critical Packages:** 90%+ (config, orchestrator, api)
- **New Code:** 100% (no exceptions)

### Coverage Report Commands
```bash
# Quick coverage check (all packages)
go test ./... -cover

# Detailed HTML report (visualize uncovered lines)
go test ./pkg/config -coverprofile=coverage.out
go tool cover -html=coverage.out -o coverage.html
open coverage.html

# CI/CD check (fail if below threshold)
go test ./... -coverprofile=coverage.out
go tool cover -func=coverage.out | grep total | awk '{print $3}' | \
  sed 's/%//' | awk '{if ($1 < 80) exit 1}'
```

### Coverage by Package (Current Baseline)
| Package | Coverage | Status | Priority |
|---------|----------|--------|----------|
| `pkg/config` | 85% | ✅ Good | Maintain |
| `pkg/orchestrator` | 72% | ⚠️ Below target | Increase to 90% |
| `pkg/voice` | 90% | ✅ Excellent | Maintain |
| `pkg/api` | 65% | ❌ Critical gap | Increase to 90% |
| `pkg/warpstore` | 55% | ❌ Critical gap | Increase to 80% |
| `cmd/api_server` | 45% | ❌ Low | Increase to 70% |

**Goal Q1 2026:** All packages ≥80%, critical packages ≥90%

---

## ✅ Test Quality Standards

### 1. Table-Driven Tests (REQUIRED)
```go
func TestValidateConfig(t *testing.T) {
    t.Parallel()
    
    tests := []struct {
        name    string
        config  *Config
        wantErr bool
        errMsg  string
    }{
        {
            name:    "valid config",
            config:  &Config{Port: 8080, Host: "localhost"},
            wantErr: false,
        },
        {
            name:    "missing port",
            config:  &Config{Host: "localhost"},
            wantErr: true,
            errMsg:  "port is required",
        },
        {
            name:    "invalid port range",
            config:  &Config{Port: 99999, Host: "localhost"},
            wantErr: true,
            errMsg:  "port out of range",
        },
    }
    
    for _, tt := range tests {
        t.Run(tt.name, func(t *testing.T) {
            t.Parallel()
            
            err := ValidateConfig(tt.config)
            
            if (err != nil) != tt.wantErr {
                t.Errorf("ValidateConfig() error = %v, wantErr %v", err, tt.wantErr)
            }
            
            if tt.wantErr && !strings.Contains(err.Error(), tt.errMsg) {
                t.Errorf("Expected error message '%s', got: %v", tt.errMsg, err)
            }
        })
    }
}
```

### 2. Parallel Tests (ALWAYS)
```go
func TestParallelExample(t *testing.T) {
    t.Parallel() // ← CRITICAL: Enables parallel execution
    
    // Test implementation...
}
```

**Why:** 10x faster test execution (30s → 3s for full suite)

### 3. Test Fixtures & Helpers
```go
// testhelpers/fixtures.go
func NewTestConfig(t *testing.T, opts ...ConfigOption) *Config {
    t.Helper() // ← Mark as helper (cleaner stack traces)
    
    cfg := &Config{
        Port: 8080,
        Host: "localhost",
        Timeout: 30 * time.Second,
    }
    
    for _, opt := range opts {
        opt(cfg)
    }
    
    return cfg
}

// Example usage in test
func TestWithFixture(t *testing.T) {
    cfg := testhelpers.NewTestConfig(t, 
        WithPort(9000),
        WithTimeout(60 * time.Second),
    )
    // Test with cfg...
}
```

### 4. Integration Tests (Separate Tags)
```go
//go:build integration
// +build integration

package api_test

func TestIntegration_FullAPIWorkflow(t *testing.T) {
    // Requires: Running Postgres, Redis, etc.
}
```

**Run unit tests only (default):**
```bash
go test ./...
```

**Run integration tests:**
```bash
go test ./... -tags=integration
```

---

## 🏗️ Test Organization

### Directory Structure
```
fluxibri_core/
├── pkg/
│   ├── config/
│   │   ├── loader.go
│   │   ├── loader_test.go          # Unit tests (same package)
│   │   └── loader_integration_test.go  # Integration tests
│   ├── orchestrator/
│   │   ├── orchestrator.go
│   │   └── orchestrator_test.go
├── tests/
│   ├── integration/                # Cross-package integration tests
│   ├── e2e/                        # End-to-end tests
│   └── benchmarks/                 # Performance benchmarks
├── testhelpers/
│   ├── fixtures.go                 # Test data generators
│   ├── mocks.go                    # Mock implementations
│   └── assertions.go               # Custom assertions
```

### Test Naming Conventions
```go
// Format: Test<FunctionName>_<Scenario>
TestLoadConfig_MissingFile          // ✅ Good
TestLoadConfig_InvalidTOML          // ✅ Good
TestLoadConfig_HappyPath            // ✅ Good

TestLoadConfig1                     // ❌ Bad (no context)
TestConfig                          // ❌ Bad (not specific)
```

---

## 🔧 Mock & Stub Patterns

### Interface-Based Mocking (Recommended)
```go
// pkg/storage/storage.go
type Storage interface {
    Get(key string) ([]byte, error)
    Set(key string, value []byte) error
}

// testhelpers/mocks.go
type MockStorage struct {
    GetFunc func(key string) ([]byte, error)
    SetFunc func(key string, value []byte) error
}

func (m *MockStorage) Get(key string) ([]byte, error) {
    if m.GetFunc != nil {
        return m.GetFunc(key)
    }
    return nil, nil
}

// Usage in test
func TestWithMock(t *testing.T) {
    mock := &MockStorage{
        GetFunc: func(key string) ([]byte, error) {
            if key == "test" {
                return []byte("value"), nil
            }
            return nil, errors.New("not found")
        },
    }
    
    // Test with mock...
}
```

---

## 📈 Test Metrics & CI/CD

### Pre-Commit Hook (Mandatory)
```bash
# .git/hooks/pre-commit
#!/bin/bash
set -e

echo "🧪 Running tests before commit..."

# Run quick tests (changed packages only)
make test-quick || {
    echo "❌ Tests failed! Fix before committing."
    exit 1
}

# Check coverage (fail if <80%)
go test ./... -coverprofile=coverage.out
COVERAGE=$(go tool cover -func=coverage.out | grep total | awk '{print $3}' | sed 's/%//')

if (( $(echo "$COVERAGE < 80" | bc -l) )); then
    echo "❌ Coverage below 80% (got $COVERAGE%)"
    exit 1
fi

echo "✅ All tests passed, coverage: $COVERAGE%"
```

### CI/CD Pipeline (GitHub Actions)
```yaml
# .github/workflows/test.yml
name: Tests

on: [push, pull_request]

jobs:
  test:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      
      - name: Setup Go
        uses: actions/setup-go@v5
        with:
          go-version: '1.23'
      
      - name: Run tests
        run: |
          go test ./... -v -race -coverprofile=coverage.out
      
      - name: Check coverage
        run: |
          COVERAGE=$(go tool cover -func=coverage.out | grep total | awk '{print $3}' | sed 's/%//')
          echo "Coverage: $COVERAGE%"
          if (( $(echo "$COVERAGE < 80" | bc -l) )); then
            echo "❌ Coverage below 80%"
            exit 1
          fi
      
      - name: Upload coverage
        uses: codecov/codecov-action@v4
        with:
          files: ./coverage.out
```

---

## 🎓 TDD Best Practices

### DO ✅
- **Write test BEFORE implementation** (Red → Green → Refactor)
- **Use table-driven tests** for multiple scenarios
- **Run `t.Parallel()`** on all tests (10x faster)
- **Use `t.Helper()`** for test utilities (cleaner stack traces)
- **Test edge cases** (nil, empty, overflow, invalid input)
- **Use `testhelpers/`** for fixtures and mocks
- **Measure coverage** (`go test -cover`)

### DON'T ❌
- **Don't skip tests** when in a hurry (technical debt)
- **Don't test implementation details** (test behavior, not internals)
- **Don't use global state** (breaks parallel tests)
- **Don't mock everything** (integration tests are valuable)
- **Don't hardcode paths** (use `t.TempDir()`)
- **Don't ignore race conditions** (run with `-race` flag)

---

## 🚀 Quick Reference Commands

```bash
# Run all tests (unit only)
go test ./...

# Run tests with coverage
go test ./... -cover

# Run tests with race detector
go test ./... -race

# Run specific test
go test ./pkg/config -run TestLoadConfig

# Run integration tests
go test ./... -tags=integration

# Generate coverage HTML report
go test ./pkg/config -coverprofile=coverage.out
go tool cover -html=coverage.out

# Run tests in watch mode (using entr)
find . -name '*.go' | entr -c go test ./...

# Quick tests (changed packages only)
make test-quick

# Full test suite + benchmarks
make test
```

---

## 📋 TDD Checklist (Before Committing)

- [ ] All new functions have tests (100% coverage for new code)
- [ ] Tests follow naming convention (`Test<Function>_<Scenario>`)
- [ ] Table-driven tests used for multiple scenarios
- [ ] All tests use `t.Parallel()`
- [ ] Coverage ≥80% (≥90% for critical packages)
- [ ] Tests pass with `-race` flag (no data races)
- [ ] Integration tests use `//go:build integration` tag
- [ ] Test fixtures in `testhelpers/` (not duplicated)
- [ ] Mock interfaces, not concrete types
- [ ] Tests are independent (no shared state)

---

## 🎯 TDD Adoption Roadmap

### Phase 1 (Week 1-2) - Foundation
- [x] Document TDD workflow and standards
- [ ] Add pre-commit hook for test enforcement
- [ ] Measure baseline coverage per package
- [ ] Identify critical gaps (pkg/api 65% → 90%)

### Phase 2 (Week 3-4) - Implementation
- [ ] Increase coverage: pkg/orchestrator (72% → 90%)
- [ ] Increase coverage: pkg/api (65% → 90%)
- [ ] Increase coverage: pkg/warpstore (55% → 80%)
- [ ] Write integration tests for API workflows

### Phase 3 (Week 5-8) - Automation
- [ ] GitHub Actions CI/CD with coverage checks
- [ ] Coverage dashboard (Codecov integration)
- [ ] Automated test reports on PR comments
- [ ] Performance regression tests (benchmarks)

---

**Last Updated:** 2026-01-05  
**Maintainer:** Fluxibri Core Team  
**References:**
- [Go Testing Package](https://pkg.go.dev/testing)
- [Test Coverage Tools](https://go.dev/blog/cover)
- [Effective Go Testing](https://dave.cheney.net/2019/05/07/prefer-table-driven-tests)

