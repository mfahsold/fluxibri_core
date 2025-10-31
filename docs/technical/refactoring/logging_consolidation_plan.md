---
title: "Logging Consolidation Plan"
summary: "A plan to refactor the codebase to enforce a consistent, structured logging pattern using the 'zap' library, replacing all instances of `log.Printf` and `fmt.Fprintf`."
updated: 2025-10-29
---

# Logging Consolidation Plan

This document outlines the plan to refactor the Fluxibri codebase to enforce a single, consistent, and structured logging pattern. This initiative is in direct response to the "DRY" (Don't Repeat Yourself) and "KISS" (Keep It Simple, Stupid) principles.

## 1. Problem Statement

The current codebase exhibits a significant inconsistency in its logging practices. The official project guideline (`AGENTS.md`, Rule `OB-001`) mandates the use of structured logging and explicitly forbids `log.Printf()`. However, a codebase search reveals widespread use of unstructured logging calls:

-   `log.Printf()`
-   `fmt.Fprintf(os.Stderr, ...)`

This violation is particularly prevalent in the `cmd/` and `tests/` directories. This mixed approach complicates log parsing, filtering, and analysis in a distributed environment.

## 2. The Proposed Standard: `zap`

The `CHANGELOG.md` indicates that `zap` is the intended structured logging library for the project. We will therefore standardize on `zap` for all logging.

**Benefits of `zap`:**

-   **High Performance**: It is one of the fastest structured logging libraries for Go.
-   **Structured by Default**: It encourages logging with key-value pairs, which is essential for machine-readable logs.
-   **Leveled Logging**: It supports different log levels (e.g., `Info`, `Warn`, `Error`, `Debug`) out of the box.

## 3. Refactoring Plan (DRY & KISS)

To ensure there is only one way to log, we will implement the following plan:

### Step 1: Create a Centralized Logging Package

A new package will be created at `pkg/logging`. This package will be the single source of truth for all logging configuration and initialization.

```go
// pkg/logging/logger.go

package logging

import (
	"go.uber.org/zap"
)

var (
	// Log is the global, configured logger for the entire application.
	Log *zap.Logger
)

// Init initializes the global logger.
func Init() {
	// For now, we'll use the default production logger.
	// This can be configured further later (e.g., to read from Viper config).
	logger, err := zap.NewProduction()
	if err != nil {
		// Fallback to a no-op logger if initialization fails.
		Log = zap.NewNop()
		return
	}
	Log = logger
}

// Sync flushes any buffered log entries.
func Sync() {
	_ = Log.Sync()
}
```

### Step 2: Initialize the Logger

The logger will be initialized once in the `main()` function of each service binary (e.g., `cmd/api_server/main.go`, `cmd/orchestrator/main.go`).

```go
// In main() function of each service
import "github.com/mfahsold/fluxibri_core/pkg/logging"

func main() {
    // ...
    logging.Init()
    defer logging.Sync()
    // ...
}
```

### Step 3: Systematically Replace Unstructured Logs

All instances of `log.Printf()` and `fmt.Fprintf(os.Stderr, ...)` will be replaced with calls to the global `logging.Log` instance.

**Example Replacement:**

**Before:**

```go
// In cmd/fluxibri/commands/ask.go
fmt.Fprintf(os.Stderr, "[ask] Connecting to orchestrator at %s...\n", addr)
```

**After:**

```go
// In cmd/fluxibri/commands/ask.go
logging.Log.Info("Connecting to orchestrator", zap.String("address", addr))
```

This approach enforces the KISS principle by providing a dead-simple, globally accessible logger, and the DRY principle by ensuring that the logger initialization and configuration logic is not repeated in every package.
