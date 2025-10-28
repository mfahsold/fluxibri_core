# Worker Abstraction Architecture

# # Overview

FluxiBri workers now use a composition-based architecture that
eliminates code duplication while preserving the `simpleworker`
framework's core functionality. This document explains how workers
"inherit" common behavior through Go's composition pattern.

# # Inheritance Through Composition

Unlike class-based inheritance, Go uses **composition** where types
embed other types to reuse functionality. The `BaseWorker` provides
common behavior that worker implementations compose into their
structure.

# ## The BaseWorker Pattern

``` go
// BaseWorker handles all shared worker lifecycle concerns
type BaseWorker struct {
    tier    string
    options *WorkerOptions
}

// Workers compose BaseWorker functionality (not inherit)
func main() {
    // Create a BaseWorker instance configured for this worker type
    worker := workerbase.New("small").
        WithModelEnv("SMALL_MODEL_PATH").
        WithAltModelEnv("MICRO_MODEL_PATH").
        WithQueueEnv("JOB_QUEUE_SMALL").
        WithDefaultQueue("jobs.small").
        WithModels([]string{viper.GetString("SMALL_MODEL_REPO")}).
        WithCustomSetup(smallWorkerSetup)

    // Execute the complete worker lifecycle
    if err := worker.Run(context.Background(), ""); err != nil {
        panic(err)
    }
}
```

# # Architecture Layers

    ┌─────────────────────────────────────────┐
    │            Worker Main Functions        │  ← cmd/worker_big/main.go, cmd/worker_small/main.go
    │                                         │  ← Configure BaseWorker with worker-specific options
    ├─────────────────────────────────────────┤
    │             BaseWorker API              │  ← pkg/workerbase/base.go
    │ • Builder methods: WithModelEnv(), etc │  ← Fluent interface for configuration
    │ • Run() method: orchestrates lifecycle  │  ← Main execution entry point
    ├─────────────────────────────────────────┤
    │        BaseWorker Implementation        │  ← pkg/workerbase/base.go
    │ • TLS setup and credential management   │  ← Handles certificates, auth
    │ • Configuration loading and logging     │  ← Environment, structured logging
    │ • Signal handling and graceful shutdown │  ← SIGINT/SIGTERM handling
    │ • Command-line flag parsing             │  ← --tls-cert, --insecure, etc.
    │ • Error handling patterns               │  ← Context cancellation logic
    └─────────────────────────────────────────┘
    │          Simpleworker Framework         │  ← pkg/simpleworker/
    │ • Job queue processing and Redis        │  ← Unchanged core functionality
    │ • gRPC communication with orchestrator  │  ← Unchanged
    │ • Node registration and heartbeats      │  ← Unchanged
    │ • Token streaming and telemetry         │  ← Unchanged
    └─────────────────────────────────────────┘

# # Inheritance Analogy

In terms of behavior, workers "inherit" like this:

``` go
// Traditional OOP inheritance would be:
// class WorkerBig extends BaseWorker

// Go composition equivalent:
type WorkerBig struct {
    *BaseWorker  // Embedded BaseWorker provides "inherited" methods
}

func NewWorkerBig() *WorkerBig {
    return &WorkerBig{
        BaseWorker: workerbase.New("big").
            WithModelEnv("BIG_MODEL_PATH").
            WithQueueEnv("JOB_QUEUE_BIG").
            // ... configure other options
    }
}
```

# # Key Design Decisions

# ## 1. Composition over Inheritance

-   **Why**: Go favors composition for better decoupling and testability
-   **Benefit**: Workers aren't tightly coupled to base implementation
    changes
-   **Pattern**: Builder pattern for configuration, composition for
    behavior reuse

# ## 2. Builder Pattern Configuration

``` go
worker := workerbase.New("tier").
    WithModelEnv("ENV_VAR").
    WithQueueEnv("QUEUE_VAR").
    WithCustomSetup(setupFunc)
```

**Benefits**: - Fluent, readable API - Method chaining - Optional
configuration - Type safety

# ## 3. Custom Setup Hooks

Workers can inject custom initialization logic:

``` go
func smallWorkerSetup(ctx context.Context, creds credentials.TransportCredentials) error {
    // Worker-specific setup (environment variables, file paths, etc.)
    backend := flag.String("backend", "", "override FLUXIBRI_BACKEND")
    flag.Parse()
    if *backend != "" {
        os.Setenv("FLUXIBRI_BACKEND", *backend)
    }
    return nil
}
```

**Use cases**: - Backend selection (--backend flag for small/big) -
Additional gRPC connections (future pico/micro enhancement) -
Worker-specific environment validation

# ## 4. Preserved Simpleworker Separation

The `simpleworker` package remains completely untouched:

``` go
// BaseWorker calls simpleworker.Run() with configured options
if err := simpleworker.Run(ctx, convertedOpts, nil); err != nil && !errors.Is(err, context.Canceled) {
    return err
}
```

**Why important**: - Zero disruption to existing functionality - Gradual
migration path for complex workers - Maintains `simpleworker` as
reusable component

# # Worker Lifecycle Flow

    Start worker process
        ↓
    Parse common flags (--tls-cert, --tls-key, --ca-cert, --insecure, --enable-streaming)
        ↓
    Configure TLS credentials
        ↓
    Load configuration and initialize logging
        ↓
    Execute custom setup hook (optional)
        ↓
    Setup signal handling (SIGINT/SIGTERM)
        ↓
    Convert BaseWorker options to simpleworker.Options
        ↓
    Run simpleworker main loop
        ↓
    Wait for shutdown signals
        ↓
    Clean shutdown (logging, connections)

# # Migration Examples

# ## Small Worker (Simple Wrapper)

``` go
func main() {
    // 35 lines total - mostly configuration
    worker := workerbase.New("small").
        WithModelEnv("SMALL_MODEL_PATH").
        WithAltModelEnv("MICRO_MODEL_PATH").
        WithQueueEnv("JOB_QUEUE_SMALL").
        WithDefaultQueue("jobs.small").
        WithModels([]string{viper.GetString("SMALL_MODEL_REPO")}).
        WithCustomSetup(backendOverrideSetup)

    if err := worker.Run(context.Background(), ""); err != nil {
        panic(err)
    }
}
```

# ## Big Worker (Simple Wrapper)

``` go
func main() {
    // 35 lines total - identical pattern
    worker := workerbase.New("big").
        WithModelEnv("BIG_MODEL_PATH").
        WithQueueEnv("JOB_QUEUE_BIG").
        WithDefaultQueue("jobs.big").
        WithModels([]string{viper.GetString("BIG_MODEL_REPO")}).
        WithCustomSetup(backendOverrideSetup)

    if err := worker.Run(context.Background(), ""); err != nil {
        panic(err)
    }
}
```

# ## Pico Worker (Completed - October 2025)

``` go
func main() {
    // PicoWorker migrated to BaseWorker pattern with latent operations preserved
    worker := workerbase.New("pico").
        WithModelEnv("LATENT_MODEL_PATH").
        WithQueueEnv("JOB_QUEUE_PICO").
        WithDefaultQueue("jobs.pico").
        WithCustomSetup(picoSetup)

    if err := worker.Run(context.Background(), ""); err != nil {
        panic(err)
    }
}

func picoSetup(ctx context.Context, creds credentials.TransportCredentials) error {
    // Initialize latent panel store, gRPC clients, warp store
    // Domain-specific initialization maintained while infrastructure abstracted
    panelStore := latent.NewPanelStore(maxSessions)
    warpClient := pb.NewRetrieverClient(conn)
    embedClient := embeddingpb.NewEmbeddingClient(conn)
    latentOps = NewLatentOperations(panelStore, warpClient, embedClient)
    return nil
}
```

**Migration Result**: Reduced from 500+ lines to \~35 lines main
function + picoSetup hook (unchanged)

# ## Pico Worker (Completed - October 2025)

``` go
func main() {
    // PicoWorker migrated to BaseWorker pattern with full picoSetup integration
    worker := workerbase.New("pico").
        WithModelEnv("LATENT_MODEL_PATH").
        WithQueueEnv("JOB_QUEUE_PICO").
        WithDefaultQueue("jobs.pico").
        WithCustomSetup(picoSetup)

    if err := worker.Run(context.Background(), ""); err != nil {
        panic(err)
    }
}

func picoSetup(ctx context.Context, creds credentials.TransportCredentials) error {
    // Complete pico-specific initialization maintained within BaseWorker pattern:
    // - Latent panel store creation and session management
    // - Warp-Core retriever and embedding service gRPC clients
    // - Warp vector store integration for document reuse
    // - LatentOperations instance initialization
    maxSessions := 1000
    panelStore := latent.NewPanelStore(maxSessions)
    conn, err := grpc.Dial(orchTarget, dialOpts...)
    warpClient := pb.NewRetrieverClient(conn)
    embedClient := embeddingpb.NewEmbeddingClient(conn)
    latentOps = NewLatentOperations(panelStore, warpClient, embedClient)
    return nil
}
```

**Migration Result**: 500+ lines → \~35 lines main + picoSetup hook
(preserves all domain logic)

# ## Micro Worker (Completed)

``` go
func main() {
    // MicroWorker migrated to BaseWorker with Perceiver-lite operations
    worker := workerbase.New("micro").
        WithModelEnv("MICRO_MODEL_PATH").
        WithAltModelEnv("WORKER_MICRO_PATH").
        WithQueueEnv("JOB_QUEUE_MICRO").
        WithDefaultQueue("jobs.micro").
        WithModels([]string{viper.GetString("MICRO_MODEL_REPO")}).
        WithCustomSetup(microSetup)

    if err := worker.Run(context.Background(), ""); err != nil {
        panic(err)
    }
}
```

# # Benefits of This Architecture

1.  **DRY Principle**: Common code centralized in one place
2.  **Maintainability**: Change TLS logic once, update all workers
3.  **Testability**: BaseWorker can be unit tested independently
4.  **Flexibility**: Custom setup hooks for worker-specific needs
5.  **Evolution-Ready**: Easy to extend for new worker types
6.  **Zero Breaking Changes**: Existing simpleworker functionality
    preserved

# # Pattern Comparison

  ------------------------------------------------------------------------------------------
  Traditional Inheritance            This Composition Pattern
  ---------------------------------- -------------------------------------------------------
  `class WorkerBig : BaseWorker`     `worker := baseWorker.WithModelEnv("BIG_MODEL_PATH")`

  Methods inherited automatically    Behavior composed explicitly

  Tight coupling to base class       Loose coupling through interfaces

  Fragile base class problem         No inheritance hierarchies

  All-or-nothing inheritance         Pick-and-choose composition

  Hard to test base functionality    BaseWorker testable in isolation
  ------------------------------------------------------------------------------------------

This architecture demonstrates how to achieve "inheritance-like"
behavior in Go through composition, resulting in more maintainable and
flexible worker implementations.
