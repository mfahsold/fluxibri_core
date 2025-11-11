---
title: "Fluxibri Quick Start (TL;DR)"
summary: Fast path to run the Fluxibri stack against the KubeAI gateway and verify it works.
updated: 2025-11-11
---

This is the shortest possible path from clone → working stack. For the
full walkthrough see `docs/how-to/quickstart/COMPLETE_SETUP_GUIDE.md`.

## 1. Prerequisites

- Go 1.22+, Docker / Docker Compose
- `git`, `make`, `bash`
- Access to the KubeAI gateway (default `https://kubeai.fluxibri.lan`)
- Optional: Petals credentials if you plan to test the swarm tier

## 2. Clone & Prepare

```bash
git clone https://github.com/mfahsold/fluxibri_core.git
cd fluxibri_core
cp .env.example .env
touch .env.local
```

Set local overrides (API keys, KubeAI endpoint, Petals config) in
`.env.local`.

## 3. Build & Launch

```bash
./scripts/quickstart.sh          # smart rebuild
./fluxibri up --non-interactive  # start stack
```

> Tip: `./fluxibri up --quick` skips optional checks for doc-only edits.

## 4. Smoke Tests

```bash
# verify API server (proxying to KubeAI)
curl -s http://localhost:8100/v1/models | jq '.data[].id'

# run a chat completion
./fluxibri ask "Hello from Fluxibri"

# Open WebUI (default)
open http://localhost:3000
```

Expect to see the `llmd-*` model aliases (they map to the configured
KubeAI tiers).

## 5. Shutdown / Cleanup

```bash
./fluxibri down
```

## Next Steps

- Need the full story? Jump to the [Complete Setup Guide](../how-to/quickstart/COMPLETE_SETUP_GUIDE.md).
- Want to wire Petals? Read `docs/how-to/deploy/Petals_Quick_Start.md`.
- Stuck? Run `./fluxibri self-check` and consult
  `docs/how-to/operations/Troubleshooting.md`.
