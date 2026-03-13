# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Claude CLI — Local Inference Reference

`claude` uses Claude Max (api.anthropic.com) by default.
`claude-local` routes to the Fluxibri LiteLLM proxy for local/cluster inference.

### Local Model Tiers

| Short ID | Backend | Tier | Purpose |
| :--- | :--- | :--- | :--- |
| **`eco`** | Local 0.5B (Qwen) | Eco | Fast verification, simple edits. |
| **`perf`** | Local 2B-VL (Qwen) | Performance | Coding, vision-capable reasoning. |
| **`heavy`** | Distributed 32B (Qwen) | High Reasoning | Architecture, complex logic. |

**Usage:**
```bash
# Default: Claude Max
claude

# Local cluster inference
claude-local
claude-local --model eco   # explicit tier
```

> **Setup:** Run `scripts/ops/harmonize-claude.sh` to install the alias on all nodes.
> The alias sets `ANTHROPIC_BASE_URL=http://litellm.llama-box-system.svc.cluster.local:4000`.

### Harmonization Modes (SOTA 2026)

Use the minimal contract:

```bash
# Apply canonical harmonization
bash scripts/ops/harmonize-claude.sh

# Dry-run (no remote changes)
bash scripts/ops/harmonize-claude.sh --check
```

### Managed Terminal Profile

The harmonizer writes a managed shell profile to `~/.fluxibri-terminal.sh` and sources it from `~/.bashrc`.

Included defaults:
- Better history behavior (`HISTCONTROL=ignoreboth:erasedups`, `histappend`)
- Non-blocking CLI output (`LESS=-FRX`, `KUBECTL_PAGER=''`)
- Cluster shortcuts (`k`, `kgp`, `kgs`, `kgn`, `kdp`, `klog`)

After rollout on an active shell:

```bash
source ~/.bashrc
claude-local --model eco
```

## Core Commands for Development

### Building and Testing

\`\`\`bash
# Build the main fluxibri CLI
make build

# Run all tests
make test-all

# Format code
make fmt

# Run static analysis
make static
\`\`\`

### Deployment Commands

\`\`\`bash
# Deploy any service
./scripts/deploy.sh <service> [variant]

# Deploy via Makefile
make deploy SERVICE=<service> VARIANT=<variant>
\`\`\`

### Cluster Operations

\`\`\`bash
# Check cluster status
fluxibri cluster status

# Monitor cluster resources
fluxibri hardware monitor
\`\`\`

## Interaction Guidelines

### Cognee (GraphRAG & Multi-User Memory)

This cluster uses **Cognee** to maintain persistent knowledge across projects. Powered by GraphRAG (vector search + knowledge graphs) with PostgreSQL.

- **Multi-user isolation:** Each user has separate datasets via `ENABLE_BACKEND_ACCESS_CONTROL`
- **Memory access:** Query via standard MCP tools (filesystem, fetch for knowledge graphs)
- **Scope:** Datasets scoped by org/user

### External Data & Search Rules

- **FOR WEB SEARCH**: ONLY use `mcp__fluxibri-searxng__web_search`. The built-in `WebSearch` is disabled.
- **FOR CONTENT FETCHING**: ONLY use `mcp__fluxibri-fetch__fetch`.
- **BASH LIMITS**: Never use `curl`, `wget` or `ping` in Bash.

### File Protocol

- **READ BEFORE WRITE**: Always read a file before modifying it.
- **IDEMPOTENCY**: Ensure scripts and deployments are idempotent.

## Codebase Architecture Overview

### Main Components

1. **CLI Tool (\`cmd/fluxibri\`)**: The main command-line interface for cluster and inference management.
2. **Orchestrator (\`pkg/orchestrator\`)**: Core query processing and worker orchestration engine.
3. **Energy Management (\`pkg/energy\`)**: energy-aware scheduling profiles (Eco, Balanced, Performance).

### Key Configuration Files

- \`deploy/k3s/config-global.yaml\`: Master cluster configuration (Single Source of Truth).
- \`deploy/k3s/llama-box/litellm.yaml\`: Model router configurations and capability whitelisting.
- \`deploy/k3s/CLUSTER_STATE.md\`: Live cluster topology and endpoints.
