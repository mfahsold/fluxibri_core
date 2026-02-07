# Fluxibri Cluster Integration Skill

This skill optimizes Claude's interaction with the Fluxibri sustainable AI cluster. It provides guidance on using the tiered model architecture, energy-aware steering, and persistent vector memory.

## Core Capabilities

### 1. Unified Metadata & Memory

Always use the `cluster-memory` tool for long-term project context.

- **Tool**: `remember` / `search_semantic`
- **When**: After significant architectural decisions, successful deployments, or complex bug fixes.
- **Why**: This memory persists across all agents and sessions in the cluster.

### 2. Multi-Tier Model Selection

Depending on the task complexity and energy state, select the appropriate tier:

- **Eco Tier (0.5B)**: Use for syntax checks, simple unit tests, and routine file listing.
- **Performance Tier (2B-VL)**: Standard coding, refactoring, and vision-related tasks.
- **Distributed/Heavy Tier (32B+)**: Deep architectural reasoning, complex debugging, and multi-file analysis.

### 3. Sustainable AI Steering

Fluxibri prioritizes energy efficiency.

- **Energy Modes**: `eco` vs `performance`.
- **Instruction**: If the cluster is in `eco` mode (check via `fluxibri hardware energy`), prefer smaller models or batch heavy tasks for low-carbon hours.

### 4. Cluster-Wide Operations

Use `cluster-fs` and `cluster-git` for operations that need to reflect across the entire k3s orchestrator. Avoid local `rm` or `git` if the operation affects distributed pods.

## Usage Guidelines

- **Context Injection**: On session start, run `search_semantic` with the current project name to hydrate your context with "Eternal Memory".
- **Validation**: Before deploying manifests, use the cluster-native `make validate` or `make diff` targets.
- **Registry**: Deployments should always point to `registry.registry.svc.cluster.local:5000`.

## Example Interaction

> "Claude, retrieve the last successful deployment state from memory and prepare a performance-tier refactor for the network policy."

1. Call `cluster-memory.search_semantic(query="last successful deployment state")`
2. Analyze energy state.
3. Use `cluster-fs` to read current `netpol.yaml`.
4. Propose changes optimized for the cluster tier.
