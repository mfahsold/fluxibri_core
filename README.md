---
title: Fluxibri Core
summary: Local-first AI orchestration with energy-aware processing
updated: 2025-10-09
---

# Fluxibri Core

**Local-First AI Orchestration** - Enterprise-grade orchestration for local AI inference with energy-aware scheduling, multi-backend support, and sub-second voice pipelines. Turns any hardware into an AI service node running llama.cpp, vLLM, or SGLang backends.

## Operational Context Selector

Choose your operational context to find targeted workflows:

| Engineer Role | Primary Workflows | Key Docs |
|---------------|-------------------|----------|
| **Deploy Engineers** | Infrastructure setup, containers, scaling | [Deploy/Setup](../../how-to/deploy/) |
| **Integration Engineers** | Backend config, model selection, performance tuning | [Integrate](../../how-to/integrate/) |
| **Configuration Engineers** | Environment validation, migrations, troubleshooting | [Configure](../../how-to/configure/) |
| **Site Reliability** | Monitoring, health dashboards, incident response | [Monitor](../../how-to/monitor/) |
| **Development Engineers** | Building workers, backends, experimental features | [Development](../../development/) |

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
# Complete environment setup and service launch
./scripts/bootstrap/quickstart.sh
```

### Option 2: Interactive TUI Setup
```bash
# Pre-flight validation and interactive deployment
./fluxibri up --preflight

# GUI alternative for interactive setup workflows
./fluxibri up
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
./fluxibri env validate

# TLS configuration check
./fluxibri tls doctor --check

# Energy policy management
./fluxibri energy mode eco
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

Full details: [docs/business/strategy/Licensing_Overview.md](docs/business/strategy/Licensing_Overview.md)

---

*Fluxibri turns any device into an AI service node. Start with [setup workflows](../../how-to/deploy/) for your operational role.*

📚 **[Complete Operational Documentation](../../how-to/)**

</final_file_content>

## Operational Documentation Navigation

| Operational Context | Primary Guides | Key Workflows |
|---------------------|---------------|---------------|
| **Setup Engineers** | [Setup Workflows](../../how-to/deploy/) | Deployment, provisioning, scaling |
| **Integration Engineers** | [Backend Selection](../../how-to/integrate/) | Backend config, performance tuning |
| **Configuration Engineers** | [Migration Processes](../../how-to/configure/) | Config validation, migrations |
| **Site Reliability** | [Problem Diagnosis](../../how-to/troubleshoot/) | Incident response, monitoring |

## Licensing

**Core:** Apache 2.0 (OSS) - **Advanced modules:** AGPL-3.0-or-later (commercial)

Full details: [docs/business/strategy/Licensing_Overview.md](docs/business/strategy/Licensing_Overview.md)

---

*Fluxibri turns any device into an AI service node. Start with [setup workflows](../../how-to/deploy/) for your operational role.*

📚 **[Complete Operational Documentation](../../how-to/)**
