---
title: "Fluxibri Command Reference"
updated: 2026-01-09
---

# Fluxibri Command Reference

*A single hummingbird's guide to all commands.*

This document is the **single source of truth** for all Fluxibri CLI
commands. Use this as your reference instead of scattered examples
across other documentation.

# # Command Patterns

Choose the right command pattern for your situation:

  ------------------------------------------------------------------------------------
  Pattern                   When to Use                   Example
  ------------------------- ----------------------------- ----------------------------
  `./fluxibri`              Built binary available        `./fluxibri up`

  `go run ./cmd/fluxibri`   Development, no binary        `go run ./cmd/fluxibri up`

  `fluxibri`                Binary in PATH                `fluxibri up`
  ------------------------------------------------------------------------------------

# # Core Commands

# ## Getting Started

# ### `fluxibri up` - Start Everything

**Most Common Command** - Launches the complete Fluxibri stack with TUI.

``` bash
# Basic usage - interactive TUI
./fluxibri up

# Non-interactive for scripts/CI
./fluxibri up --non-interactive

# Quick start (assumes prerequisites met)
./fluxibri up --quick

# With preflight checks only
./fluxibri up --preflight-only
```

**What it does:** - Checks prerequisites (Go, Docker, ports) - Downloads
missing models - Starts Redis, orchestrator, workers, and services -
Opens interactive TUI for management

**Common issues:** - Port conflicts → Set `REDIS_PORT=6380` in `.env` -
Missing models → Run `./fluxibri model env` first - Docker issues → Run
`./fluxibri check --strict`

# ### `fluxibri down` - Stop Everything

``` bash
./fluxibri down
```

Stops all running services and cleans up containers.

# ## Development Workflow

# ### `fluxibri devstack` - Development Stack

For active development with live reloading:

``` bash
# Build and start development stack
./fluxibri devstack --build

# Start without rebuilding
./fluxibri devstack
```

**Difference from `up`:** Development mode with hot reloading and
verbose logging.

# ### `fluxibri build` - Build Artifacts

Builds Docker images and binaries:

``` bash
# Build everything
./fluxibri build

# Build specific target
./fluxibri build --target worker_small
```

# ## Management Commands

# ### `fluxibri check` - System Health

``` bash
# Basic health check
./fluxibri check

# Strict validation (prerequisites)
./fluxibri check --strict

# Specific component
./fluxibri check redis
```

# ### `fluxibri logs` - View Logs

``` bash
# All service logs (interactive TUI)
./fluxibri logs

# TUI with specific service pre-filtered
./fluxibri logs --filter retriever

# Stream to stdout for scripting/grep
./fluxibri logs --plain --filter orchestrator
```

# ### `fluxibri monitor` - System Monitor

``` bash
./fluxibri monitor
```

Real-time system metrics and health monitoring.

# ## Model Management

# ### `fluxibri model` - Model Operations

``` bash
# Check model environment
./fluxibri model env

# Download missing models
./fluxibri model env --download

# List available models
./fluxibri model list
```

# ## Configuration

# ### `fluxibri config` - Configuration Management

``` bash
# Edit configuration
./fluxibri config

# Validate configuration
./fluxibri config --validate

# Show current config
./fluxibri config --show
```

# ## Advanced Commands

# ### `fluxibri doctor` - Diagnose Issues

``` bash
./fluxibri doctor
```

Automated diagnosis and fix suggestions for common problems.

# ### `fluxibri api` - API Server

``` bash
# Start API server
./fluxibri api server

# API client operations
./fluxibri api health
```

# # Command Line Options

# ## Global Flags

  Flag        Description         Example
  ----------- ------------------- ----------------------------
  `-v`        Verbose output      `./fluxibri up -v`
  `--trace`   Maximum verbosity   `./fluxibri build --trace`
  `--help`    Show help           `./fluxibri up --help`

# ## Mode Selection

  ------------------------------------------------------------------------------------------
  Flag                  Description                      Example
  --------------------- -------------------------------- -----------------------------------
  `--non-interactive`   Disable TUI                      `./fluxibri up --non-interactive`

  `--quick`             Skip preflight checks            `./fluxibri up --quick`

  `--preflight-only`    Only run checks                  `./fluxibri up --preflight-only`
  ------------------------------------------------------------------------------------------

# ## Role Selection (Multi-node)

  --------------------------------------------------------------------------------------------------------------------
  Flag                    Description                      Example
  ----------------------- -------------------------------- -----------------------------------------------------------
  `--role controller`     Run controller services          `./fluxibri up --role controller`

  `--role workers`        Run worker services              `./fluxibri up --role workers`

  `--controller <host>`   Specify controller host          `./fluxibri up --role workers --controller <CONTROLLER_IP>`
  --------------------------------------------------------------------------------------------------------------------

# # Environment Variables

Key variables that affect command behavior:

  Variable                    Default      Description
  --------------------------- ------------ ---------------------------
  `FLUXIBRI_NONINTERACTIVE`   `0`          Set to `1` to disable TUI
  `REDIS_PORT`                `6379`       Redis port
  `MODEL_CACHE`               `./models`   Model storage directory
  `LOG_LEVEL`                 `info`       Logging level

# # Quick Reference

# ## Daily Development

``` bash
./fluxibri up --non-interactive    # Start stack
./fluxibri logs                    # Check logs
./fluxibri down                    # Stop stack
```

# ## First Time Setup

``` bash
./fluxibri check --strict         # Verify prerequisites
./fluxibri model env --download   # Get models
./fluxibri up                     # Start with TUI
```

# ## Troubleshooting

``` bash
./fluxibri doctor                 # Diagnose issues
./fluxibri check --strict         # Validate setup
./fluxibri logs --plain           # Monitor logs from the shell
```

# # Related Documentation

-   **[Setup Decision Tree](../guides/Setup_Decision_Tree.md)** - Choose
    the right setup approach
-   **[Troubleshooting
    Guide](../guides/Troubleshooting_Consolidated.md)** - Common issues
    and solutions
-   **[Environment Variables](../../3_reference/Environment_Variables_Complete.md)** - Complete
    environment reference

------------------------------------------------------------------------

*This command reference is the single source of truth. If you find
conflicting information elsewhere, this document takes precedence.*
