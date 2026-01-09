---
title: ".golangci.yml - REQUIRED configuration"
updated: 2026-01-09
---

## Brief overview
Concrete implementation rules for immediate application based on Go code quality standards. These rules define specific patterns that must be followed in Fluxibri codebase, with clear enforcement mechanisms and examples.

## Error Handling Patterns (MANDATORY)

**Rule EH-001: Always use errors.Wrap() with %w verb**
- **Standard Pattern**:
  ```go
  // Correct - proper error chaining
  return fmt.Errorf("failed to load model %s: %w", modelPath, err)

  // Better with context
  return fmt.Errorf("load model %q from %q: %w", modelName, modelPath, err)
  ```

- **Enforcement**: `golangci-lint` rule: `goerr113` (enable in `.golangci.yml`)
- **Trigger Cases**: Any error return or panic with underlying error
- **git commit -m "fix(EH-001): wrap underlying model load error with context"**

**Rule EH-002: No bare error returns in exported functions**
- **Standard Pattern**:
  ```go
  // ❌ WRONG - bare error return
  func (s *Service) Process(req *Request) error {
      if err := s.validate(req); err != nil {
          return err  // NO CONTEXT ADDED
      }
  }

  // ✅ CORRECT - always add context
  func (s *Service) Process(req *Request) error {
      if err := s.validate(req); err != nil {
          return fmt.Errorf("process request %s: %w", req.ID, err)
      }
  }
  ```

- **Enforcement**: Code review requirement + potential lint rule
- **Trigger Cases**: Exported functions/methods with bare error returns

## Interface Segregation (MANDATORY)

**Rule IF-001: Maximum 5 methods per interface**
- **Standard Pattern**:
  ```go
  // ❌ WRONG - God interface
  type LLMService interface {
      Infer(prompt string) (string, error)       // 1
      StreamInfer(prompt string) (<-chan string, error) // 2
      Encode(text string) ([]float32, error)     // 3
      GetStats() (Stats, error)                  // 4
      HealthCheck() (HealthStatus, error)       // 5
      Shutdown() error                           // 6 - TOO MANY
      Config() Config                            // 7 - WAY TOO MANY
  }

  // ✅ CORRECT - Segregated interfaces
  type InferenceEngine interface {
      Infer(prompt string) (string, error)
      StreamInfer(prompt string) (<-chan string, error)
  }

  type EmbeddingsProvider interface {
      Encode(text string) ([]float32, error)
  }

  type HealthChecker interface {
      HealthCheck() (HealthStatus, error)
      GetStats() (Stats, error)
  }

  type Shutdownable interface {
      Shutdown() error
  }
  ```

- **Enforcement**: Code review requirement + cyclomatic complexity checks
- **Trigger Cases**: Any interface definition with >5 methods

**Rule IF-002: Interface composition over inheritance**
```go
// ✅ CORRECT - Compose interfaces
type MultimodalService interface {
    InferenceEngine
    EmbeddingsProvider
    HealthChecker
}
```

## Testing Standards (MANDATORY)

**Rule TS-001: 80%+ code coverage required**
- **Standard Pattern**: `make test-cover` must pass threshold
- **Enforcement**: CI/CD failure on coverage <80%
- **Trigger Cases**: Pull requests, main branch pushes

**Rule TS-002: Table-driven tests for exported functions**
- **Standard Pattern**:
  ```go
  func TestWorkerSelector_Select(t *testing.T) {
      tests := []struct {
          name     string
          query    Query
          workers  []WorkerInfo
          want     WorkerInfo
          wantErr  bool
      }{
          {
              name: "select by capacity",
              query: Query{Complexity: 0.8},
              workers: []WorkerInfo{
                  {Name: "small", Capacity: 10},
                  {Name: "big", Capacity: 100},
              },
              want: WorkerInfo{Name: "big"},
          },
          // ... more test cases
      }

      for _, tt := range tests {
          t.Run(tt.name, func(t *testing.T) {
              selector := NewWorkerSelector(tt.workers)
              got, err := selector.Select(tt.query)
              if tt.wantErr {
                  assert.Error(t, err)
                  return
              }
              assert.NoError(t, err)
              assert.Equal(t, tt.want, got)
          })
      }
  }
  ```

- **Enforcement**: Code review requirement for exported functions
- **Trigger Cases**: Any exported function without table-driven test

**Rule TS-003: Parallel test execution**
```go
func TestParallelExample(t *testing.T) {
    t.Parallel()  // REQUIRED for all test funcs

    // Test logic here
}
```

- **Enforcement**: `golangci-lint` rule: `tparallel`
- **Trigger Cases**: Any test function without `t.Parallel()`

## Configuration Standards (MANDATORY)

**Rule CF-001: Viper-only configuration access**
- **Standard Pattern**:
  ```go
  // ✅ CORRECT - Viper access
  func getRedisAddr() string {
      return viper.GetString("REDIS_ADDR")
  }

  // ❌ WRONG - Direct os.Getenv()
  func getRedisAddr_BROKEN() string {
      return os.Getenv("REDIS_ADDR")
  }
  ```

- **Enforcement**: Code review ban on `os.Getenv()` + optional lint rule
- **Trigger Cases**: Any config access not through Viper

**Rule CF-002: Environment variable precedence documentation**
```go
// In config package initialization:
viper.SetDefault("REDIS_ADDR", "localhost:6379")
viper.BindEnv("REDIS_ADDR", "REDIS_ADDR")

// Hierarchy (lowest to highest):
// 1. viper.SetDefault() in code
// 2. .env file
// 3. .env.local (developer overrides)
// 4. Environment variables
// 5. Runtime viper.Set() calls
```

## Observability Standards (MANDATORY)

**Rule OB-001: Structured logging with context**
- **Standard Pattern**:
  ```go
  // ✅ CORRECT - Contextual structured logging
  logger.Sugar().Infow("worker registered",
      "worker_id", workerID,
      "tier", tier,
      "capacity", capacity,
      "service", "orchestrator",
  )

  // ❌ WRONG - Printf-style logging
  log.Printf("Worker %s registered with capacity %d", workerID, capacity)
  ```

- **Enforcement**: Structured logging linter (possible `golangci-lint` plugin)
- **Trigger Cases**: Any log call without structured fields

**Rule OB-002: Health endpoints required for all services**
```go
func (s *Service) healthHandler(w http.ResponseWriter, r *http.Request) {
    // REQUIRED: /health endpoint (liveness)
    // REQUIRED: /ready endpoint (readiness)
    // OPTIONAL: /metrics endpoint (Prometheus)
}
```

- **Enforcement**: Integration test validation
- **Trigger Cases**: Any long-running service without health endpoints

## Performance Standards (MANDATORY)

**Rule PF-001: sync.Pool for expensive object reuse**
- **Standard Pattern**:
  ```go
  var vectorPool = sync.Pool{
      New: func() interface{} {
          return make([]float32, 768) // BERT embedding size
      },
  }

  func getEmbeddings(texts []string) ([][]float32, error) {
      embeddings := make([][]float32, len(texts))

      for i, text := range texts {
          vec := vectorPool.Get().([]float32)
          defer vectorPool.Put(vec[:0]) // return to pool

          err := encodeText(text, vec)
          // ... rest of logic
      }

      return embeddings, nil
  }
  ```

- **Enforcement**: Code review for memory allocations in hot paths
- **Trigger Cases**: Loops creating expensive objects repeatedly

## Code Quality Enforcement

**Rule CQ-001: golangci-lint configuration standardization**
```yaml
# .golangci.yml - REQUIRED configuration
linters:
  enable:
    - goerr113      # Error wrapping checks
    - tparallel     # Parallel test requirement
    - exportloopref # Exported loop variable issues
    - gocritic      # Go code improvements

linters-settings:
  goerr113:
    check-type-assertions: true
    check-exhaustive-switch: true
```

- **Enforcement**: Pre-commit hook validation
- **Trigger Cases**: Code changes without compliant linting

**Rule CQ-002: Commit message format**
```
feat: add multinode health check endpoints
fix(EH-001): wrap underlying model load error with context
refactor: extract interface segregation patterns
docs: updateaglio API documentation
```

- **Enforcement**: Pre-commit hook validation + PR template
- **Trigger Cases**: All commits following conventional commit format

## Migration Timeline

- **Phase 1 (Immediate)**: EH-001, TS-002, TS-003 - Error handling and testing patterns
- **Phase 2 (This Sprint)**: IF-001, CF-001 - Interface segregation and config patterns
- **Phase 3 (Next Sprint)**: OB-001, PF-001 - Observability and performance patterns
- **Phase 4 (Ongoing)**: All rules enforced in CI/CD

## Success Metrics

- **Lint Coverage**: 0 recoverable lint issues
- **Test Coverage**: 80%+ maintained across all packages
- **Error Quality**: All exported funcs provide context on error returns
- **Interface Complexity**: Average interface size <3 methods
- **Performance Regression**: Benchmarks track GC pressure and allocation efficiency
