---
title: "n8n Smart Router Changelog"
summary: Version history and fixes for the Smart LLM Router workflow
updated: 2025-11-13
---

# n8n Smart Router Changelog

## [1.0.2] - 2025-11-13

### Fixed

- **Model Name Mismatch**: Corrected model names to match KubeAI CRD format
  - **Problem**: Workflow used Ollama-style names (`qwen2.5:7b-instruct`) instead of KubeAI model names
  - **Root Cause**: KubeAI Model CRDs use hyphenated names (`qwen2-5-7b`, not `qwen2.5:7b-instruct`)
  - **Solution**: Updated JavaScript routing logic with correct model names:
    - `qwen2.5:7b-instruct` → `qwen2-5-7b`
    - `qwen2.5-coder:7b-instruct` → `qwen2-5-coder-7b`
    - `qwen2.5:14b-instruct` → `qwen2-5-14b-instruct`
  - **Impact**: Workflow now successfully routes to existing KubeAI models

## [1.0.1] - 2025-11-13

### Fixed

- **Authentication Error**: Changed HTTP Request node from "predefinedCredentialType" to "none"
  - **Problem**: Workflow failed with "Credentials not found" error
  - **Root Cause**: KubeAI internal service doesn't require authentication
  - **Solution**: Set `authentication: "none"` in "Call KubeAI LLM" node
  - **Impact**: Workflow now works out-of-the-box without credential setup

### Changed

- Updated README.md with troubleshooting section for authentication errors
- Added explicit documentation about no-auth requirement for internal cluster calls

## [1.0.0] - 2025-11-13

### Added

- Initial release of Smart LLM Router workflow
- Complexity-based routing logic (simple/code/complex)
- Integration with KubeAI OpenAI-compatible endpoint
- Support for 3 models: qwen2.5:7b, qwen2.5-coder:7b, qwen2.5:14b
- JavaScript-based complexity analyzer with pattern matching
- Comprehensive documentation and installation guide

### Performance Targets

- 37% reduction in token-params (cost savings)
- 53% faster simple queries (1.5s vs 3.2s)
- 44% faster code queries (1.8s vs 3.2s)
- Same latency for complex queries (3.2s, better quality)

---

## Migration Guide (1.0.0 → 1.0.1)

If you imported v1.0.0 and see authentication errors:

**Option 1: Quick Fix (30 seconds)**
1. Open workflow in n8n
2. Click "Call KubeAI LLM" node
3. Change Authentication from "Predefined Credential Type" to "None"
4. Save workflow

**Option 2: Re-import (2 minutes)**
1. Delete old workflow in n8n
2. Import fresh from: `infra/n8n/workflows/smart-llm-router.json`
3. Save and test

---

## Known Issues

- **None** (all major issues resolved in v1.0.1)

## Planned Features (v1.1.0)

- [ ] Confidence scoring for routing decisions
- [ ] Prometheus metrics export
- [ ] Fallback logic for model unavailability
- [ ] Query caching for identical requests
- [ ] Support for streaming responses
