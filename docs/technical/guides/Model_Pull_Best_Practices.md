---
title: Model Pull Best Practices
summary: Tips for loading local LLM weights efficiently
---

*A nimble flutter gets models ready to answer without delay.*

This guide collects lessons from popular projects like `llama.cpp`, `Ollama` and `vLLM` on loading weights quickly and keeping memory use modest. For now it is a stub for future expansion.

- Prefer `snapshot_download()` with `resume_download=True` to recover from interruptions.
- Cache models under `FLUXIBRI_MODEL_DIR` and verify file integrity before loading.
- Use `torch_dtype` and quantisation (`bitsandbytes`) to reduce VRAM needs.
- Study `llama.cpp` for CPU-friendly GGUF loading and streaming techniques.

*Takeaway: combine proven tools with small optimisations to keep the system light on its wings.*
