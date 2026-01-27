# Fluxibri Claude Code Plugin

This plugin packages the Fluxibri Cluster's MCP servers and specialized skills for use with [Claude Code](https://code.claude.com).

## Installation

To install this plugin in your local Claude Code instance:

```bash
# From within the fluxibri_core directory
claude plugin install ./integrations/claude-plugin
```

## Included Components

- **MCP Servers**:
  - `cluster-memory`: Persistent semantic search and vector storage.
  - `cluster-fs`: Cluster-wide filesystem access via K3s.
  - `cluster-fetch`: High-performance web fetching.
  - `cluster-git`: Distributed git operations.
  - `cluster-searxng`: Privacy-preserving search.
- **Skills**:
  - `cluster-guide`: Teaches Claude about tiered logic, energy steering, and the "Eternal Memory" strategy.

## Requirements

- `kubectl` configured with access to the Fluxibri cluster.
- `k3s` cluster running the standard Fluxibri MCP deployments.
