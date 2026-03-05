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

### Open Brain (Hybrid Memory & RAG)

This cluster uses a cross-repository, cross-node persistent memory server to maintain context on projects, powered by PostgreSQL/pgvector.

- **Tools**: Use `mcp__open-brain__store_memory` to store architecture decisions.
- **Discovery**: Use `mcp__open-brain__search_knowledge` at start of session to retrieve past insights for the current project.
- **Scope**: Memory is scoped by `org_id` and `user_id`. Use "Acme Corp" / your user for testing, or default developer scopes for core work.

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
