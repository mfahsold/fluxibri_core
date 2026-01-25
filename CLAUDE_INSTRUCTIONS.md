---
title: "Claude (Cline) Instructions"
summary: "Quick reference for using Claude/Cline with Fluxibri's llama.cpp inference stack"
updated: 2026-01-20
---

## Claude / Cline — Fluxibri Integration

This file provides guidance for using Claude Code and Cline with Fluxibri.

## Current LLM Stack

Fluxibri uses **llama.cpp** (llama-box) for inference:
- **API Endpoint**: `http://llama-box-api-distributed.llama-box-system.svc.cluster.local:8080/v1`
- **External**: Via NodePort `:30080` or Traefik ingress

See [LLM_Inference_Stack_Guide.md](docs/3_reference/LLM_Inference_Stack_Guide.md) for details.

## Cline MCP Settings

Cline (Claude VS Code extension) MCP settings location:

```text
~/.config/Code/User/globalStorage/saoudrizwan.claude-dev/settings/cline_mcp_settings.json
```

Example config available in `examples/cline-mcp-fluxibri-search.json`.

## Testing Local Inference

```bash
# Test llama-box API
curl http://<node-ip>:30080/v1/models
curl -X POST http://<node-ip>:30080/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{"model":"<model-id>","messages":[{"role":"user","content":"Hello"}]}'
```

## Useful Links

- LLM Stack: [docs/3_reference/LLM_Inference_Stack_Guide.md](docs/3_reference/LLM_Inference_Stack_Guide.md)
- Agent guidelines: [AGENTS.md](AGENTS.md)
- Service endpoints: [docs/3_reference/Service_Endpoints.md](docs/3_reference/Service_Endpoints.md)

---

*Note: Claude Code Router and KubeAI integration docs were archived (2026-01-20) when the LLM stack migrated to llama.cpp.*