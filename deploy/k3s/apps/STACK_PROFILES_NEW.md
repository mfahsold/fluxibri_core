# Stack Profiles - Application Deployment Categories

This document defines the logical grouping of applications in the Fluxibri cluster for selective deployment.

## Categories

### Base Services (Essential)
Minimal required services for cluster operation:
- `shared-storage` - Persistent volume claims
- `search` - SearXNG (local web search for MCP)

**Deploy with**: `kubectl apply -k deploy/k3s/apps/base/`

### Optional Services (Heavy Apps)
Resource-intensive applications for specific use cases:
- `open-webui` - Web UI for LLM interaction
- `n8n` - Workflow automation
- `comfyui` - Image generation/processing
- `montage-ai` - AI collaboration tools
- `visual-chess-opener` - Chess analysis

**Deploy with**: `kubectl apply -k deploy/k3s/apps/optional/`

## Stack Profiles

### Minimal Stack
Core infrastructure + Base services only:
```bash
make deploy-core
kubectl apply -k deploy/k3s/apps/base/
```

**Use when**: Limited resources, development environment, testing

### Full Stack
Everything including heavy applications:
```bash
make deploy-core
kubectl apply -k deploy/k3s/apps/
```

**Use when**: Production, full feature access, sufficient resources

## Anti-Addition-Bias Principle

Following [Klotz et al., Nature 2021](https://doi.org/10.1038/s41586-021-03380-y) on Subtraction Neglect:

- **Default to Minimal**: Start with base services only
- **Explicit Opt-In**: Add optional apps when needed, not preemptively
- **Regular Audit**: Remove unused optional services
- **Measure Cost**: Track resource consumption per optional service

**Question before deploying optional services**: "Do we actively need this, or are we adding it 'just in case'?"

## Migration from Legacy All-In-One

Previous state: All apps deployed together (no separation).

**Migration path**:
```bash
# 1. Undeploy all apps
kubectl delete -k deploy/k3s/apps/

# 2. Deploy base only
kubectl apply -k deploy/k3s/apps/base/

# 3. Optionally deploy heavy apps
kubectl apply -k deploy/k3s/apps/optional/
```

**Status**: Soft-deprecated - All-in-one deployment via `deploy/k3s/apps/` still works but discouraged.
