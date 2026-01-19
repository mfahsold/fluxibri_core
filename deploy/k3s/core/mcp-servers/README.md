# MCP Servers Deployment

**Status: PRODUCTION** - 5 MCP servers operational.

## Quick Status

```bash
kubectl get pods -l fluxibri.ai/component=mcp
```

| Server | Replicas | Status |
|--------|----------|--------|
| mcp-filesystem | 2 | Running |
| mcp-fetch | 3 | Running |
| mcp-git | 2 | Running |
| mcp-searxng | 2 | Running |
| mcp-sqlite | 1 | Running |

## Deploy

```bash
# Deploy all MCP servers
kubectl apply -k .

# Or via make
make mcp-deploy
```

## Build Images

```bash
# Build all (multi-arch: amd64 + arm64)
make build-mcp-all

# Build individual
make build-mcp-filesystem
make build-mcp-fetch
make build-mcp-git
```

## Test

```bash
# List tools from filesystem server
echo '{"jsonrpc":"2.0","id":1,"method":"tools/list"}' | \
  kubectl exec -i deployment/mcp-filesystem -- node dist/index.js /workspace | jq
```

## Files

| File | Description |
|------|-------------|
| `kustomization.yaml` | Main Kustomize config |
| `base/` | Kustomize base template (DRY pattern) |
| `overlays/` | Per-server patches |
| `Dockerfile.*` | Multi-arch build files |
| `build-all-mcp-servers.sh` | Build script |
| `smoke-tests.sh` | Post-deploy validation |

## Documentation

Full documentation: [docs/2_how-to/dev/MCP_Servers.md](../../../../docs/2_how-to/dev/MCP_Servers.md)

---

*Last updated: 2026-01-19*
