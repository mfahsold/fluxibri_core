> **ARCHIVED 2026-02-21** — The claude-cluster/claude-pro split has been dissolved.
> See `CLAUDE.md` for the current `claude-local` alias approach.

---

---
title: "Claude Cluster Integration Guide"
summary: "Parallel usage of Claude Pro and Fluxibri Cluster models in the CLI"
updated: 2026-01-27
---

# Claude Cluster Integration Guide

This guide explains how to use the Fluxibri Claude Cluster Gateway to run the Claude CLI with local tools and models, while maintaining your standard Claude Pro installation for production workloads.

## 🚀 The Architecture: Home Isolation

Fluxibri follows a **Home Isolation Pattern**. This allows you to maintain two separate environments on the same machine without authentication conflicts or configuration drift.

* **Claude Pro (Standard)**: Uses your default `~/.claude` directory and official Anthropic APIs.
* **Claude Cluster (Fluxibri)**: Uses a dedicated `~/.claude-cluster` directory and the local gateway at `http://claude.fluxibri.lan`.

Running `claude-cluster` **automatically symlinks** your file history, projects, and shell snapshots from your Pro environment. This means you keep your context (recently edited files, etc.) but use local compute and tools.

## 🛠️ Usage & Commands

The environment is harmonized across all cluster nodes. You can use the following aliases:

| Alias | Environment | Backend | Use Case |
| :--- | :--- | :--- | :--- |
| `claude` | **Pro** | `api.anthropic.com` | Official models, billing-based quota. |
| `claude-cluster` | **Cluster** | `claude.fluxibri.lan` | Fluxibri models, local tools (MCP), Together AI. |

### Switching Models in the CLI

The environment is optimized for speed and simplicity. You can switch between models using short IDs. By default, sessions start with the **eco** (0.5B model) to save costs.

```bash
# Inside the Claude CLI
/model
# (Shows: eco, perf, heavy, cloud-k, cloud-m, cloud-k25)

/model perf
# (Switches to the Performance tier 2B-VL model)
```

## 🔍 Model Discovery

### 1. View Available Models & Metadata

To see the available models along with their hardware descriptions and tiers:

```bash
curl http://claude.fluxibri.lan/v1/models | jq .
```

### Typical Mappings

| CLI ID | Tier | Description |
| :--- | :--- | :--- |
| `eco` | Eco | 0.5B - Lowest power, fast (CPU) |
| `perf` | Performance | 2B-VL - Standard visual tier (GPU) |
| `heavy` | Distributed | 32B+ - High reasoning (Distributed) |
| `cloud-k` | Cloud | Kimi-K2-Thinking (Deep Reasoning) |
| `cloud-m` | Cloud | Ministral-3-14B (Knowledge Dense) |
| `cloud-k25` | Cloud | Kimi-K2.5 (Latest) |

## 🧩 Centralized Tooling (MCP)

Your cluster tools (Filesystem, Git, Search) are defined in a central ConfigMap. This ensures that every node in your cluster has the exact same capabilities.

**To update tools for the entire cluster:**

```bash
kubectl edit cm -n fluxibri-apps claude-cluster-mcp-config
```

The next time you run `claude-cluster`, the new tools will be active.

## ❓ Troubleshooting

### "Unknown skill" errors

This usually means your local plugins are out of sync.

1. Exit `claude-cluster`.
2. Run `claude update` in standard mode.
3. Restart `claude-cluster`.

### DNS Resolution

If `claude.fluxibri.lan` is unreachable:
Run the synchronization script to fix your `/etc/hosts`:

```bash
bash scripts/ops/cluster-harmonize.sh
```

