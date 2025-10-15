---
title: Fluxibri Core
summary: Local-first AI orchestration with energy-aware processing
updated: 2025-10-15
review:
  needed: true
  tags:
    - quickstart_ref
    - health_cmds
    - stack_control
    - ask_vs_prompt
    - tls
  summary: "Consolidate references; link to CommonCommands, CLI reference, and quickstart snippet to avoid duplication."
---

# Fluxibri Core

**Local-First AI Orchestration** - Enterprise-grade orchestration for local AI inference with energy-aware scheduling, multi-backend support, and sub-second voice pipelines. Turns any hardware into an AI service node running llama.cpp, vLLM, or SGLang backends.

## Operational Contexts

Choose your operational focus area:

| Role | Responsibilities |
|------|------------------|
| **Deploy Engineers** | Infrastructure setup, containers, scaling |
| **Integration Engineers** | Backend config, model selection, performance tuning |
| **Configuration Engineers** | Environment validation, migrations, troubleshooting |
| **Site Reliability** | Monitoring, health dashboards, incident response |
| **Development Engineers** | Building workers, backends, experimental features |

## System Characteristics

Architectural Overview:
- **Warp-Core Engine** - High-performance vector indexing with SIMD optimizations and GPU acceleration
- **Latent Space Computing** - 50-80% token reduction via vector-based reasoning pipelines
- **Honey Badger Orchestration** - Energy-aware load balancing across grid/battery/solar pricing
- **Multi-Backend Adaptation** - Automatic backend selection (llama.cpp/vLLM/SGLang) with performance tuning
- **Voice-First Infrastructure** - WebRTC STT/TTS with <1.5s latency for kiosk/embedded use
- **Enterprise Integration** - GRPC node registry, Redis state management, OpenAI-compatible API bridge

## Getting Started

### Option 1: Automated Quickstart
```bash
# Complete environment setup and service launch (first run)
./scripts/quickstart.sh --force-build --prebuild-all
```

### Option 2: Interactive TUI Setup
```bash
# Pre-flight validation and interactive deployment
./fluxibri up --preflight

# GUI alternative for interactive setup workflows
./fluxibri up
# Tip: use --quick for a headless Quick Up
# ./fluxibri up --quick
```

### Option 3: Manual Dev Environment
```bash
# Advanced development environment with full control
./fluxibri dev-up

# Graceful environment teardown
./fluxibri dev-down
```

## Operation Examples

### Query Interface
```bash
# Interactive query with context retrieval
./fluxibri ask "What is the role of energy-aware scheduling?"

# Direct LLM request with streaming
./fluxibri prompt "Generate a summary of fluxibri architecture"

# Voice transcription
./fluxibri voice transcribe audio.wav --lang en
```

### Management Commands
```bash
# Health diagnostics
./fluxibri self-check

# Environment validation
./fluxibri check

# TLS configuration check
./fluxibri tls doctor --check

# Energy policy management
./fluxibri energy mode --mode eco
```

### OpenAI-Compatible API
```bash
# Chat completions API (compatible with OpenAI clients)
curl -X POST http://localhost:8100/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{"model": "fluxibri", "messages": [{"role": "user", "content": "Hello"}]}'
```

## Licensing

**Core:** Apache 2.0 (OSS) - **Advanced modules:** AGPL-3.0-or-later (commercial)

Full details: `docs/business/strategy/Licensing_Overview.md`

---

Note: Use the TUI to manage the stack; avoid manual `docker compose` commands. Start with [setup workflows](docs/how-to/deploy/) and browse the [operational docs](docs/how-to/).

## Operational Documentation Navigation

| Operational Context | Primary Guides | Key Workflows |
|---------------------|---------------|---------------|
| **Setup Engineers** | `docs/how-to/deploy/setup-workflows.md` | Deployment, provisioning, scaling |
| **Integration Engineers** | `docs/how-to/integrate/backend-selection.md` | Backend config, performance tuning |
| **Configuration Engineers** | `docs/how-to/configure/migration-processes.md` | Config validation, migrations |
| **Site Reliability** | `docs/how-to/troubleshoot/problem-diagnosis.md` | Incident response, monitoring |
