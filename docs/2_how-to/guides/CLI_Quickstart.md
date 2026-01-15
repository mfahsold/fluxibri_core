---
title: "CLI Quickstart"
summary: "Essential Fluxibri CLI commands for local development"
updated: 2026-01-15
---

# CLI Quickstart

Quick reference for the `fluxibri` CLI. For cluster development, see [Developer Quickstart](../dev/Developer_Quickstart.md).

## Prerequisites

- Go 1.25+
- Docker with compose
- Redis (via Docker or local)

## Quick Start

```bash
# Clone and setup
git clone git@github.com:fluxibri/fluxibri_core.git
cd fluxibri_core
cp .env.example .env  # Edit MODEL_CACHE, HF_TOKEN

# Start everything
./fluxibri up -v
```

## Essential Commands

| Command | Description |
|---------|-------------|
| `./fluxibri up` | Start all services (TUI) |
| `./fluxibri up --non-interactive` | Headless mode |
| `./fluxibri down` | Stop services |
| `./fluxibri logs` | View service logs |
| `./fluxibri self-check` | Health check |
| `./fluxibri prompt "Hello"` | Send a prompt |
| `./fluxibri prompt "Hello" --stream` | Streaming response |

## Build Commands

```bash
./fluxibri build          # Build all images
./fluxibri devstack       # Start dev stack
./fluxibri cleanup        # Clean up containers
```

## Distributed Mode

```bash
# Controller node
./fluxibri up --role controller -v

# Worker nodes
export REDIS_URL=redis://$CONTROLLER_IP:6379/0
./fluxibri up --role workers --controller $CONTROLLER_IP -v
```

## Troubleshooting

```bash
# Check health
./fluxibri self-check

# Reset environment
./fluxibri cleanup --skip-prune --force
./fluxibri down --prune-builder  # Clear build cache
```

## Further Reading

- [Developer Onboarding](../dev/Developer_Onboarding.md) - Complete setup
- [Environment Variables](../../3_reference/Environment_Variables_Complete.md) - All config options
- [Distributed Cluster Quickstart](Distributed_Cluster_Quickstart.md) - Multi-node setup
