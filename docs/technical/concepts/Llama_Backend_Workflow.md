---
title: Llama Backend Workflow
summary: Pseudocode for the interaction between build scripts and the local LLM service.
updated: 2026-10-07
---

*A tiny wingbeat ties build steps to runtime magic.*

This note illustrates how `fluxibri`, the model download helpers and the `llm_service` package fit together.

```bash
# fluxibri up
go run ./cmd/llama_flags     # writes local_env/llama_env.sh
build_everything.sh          # builds libllama.a if missing
fluxibri devstack --build
```

```go
// In pkg/llm_service/service.go
func NewFromEnv(modelPath string) (Service, error) {
    switch os.Getenv("FLUXIBRI_BACKEND") {
    case "llama-server":
        return NewLlamaServer(os.Getenv("LLAMA_SERVER_ENDPOINT")), nil
    case "onnx":
        return NewONNXService(os.Getenv("ONNX_MODEL_PATH"))
    default:
        return NewLLama(modelPath)
    }
}
```

Takeaway: when `libllama.a` and the GGUF weights exist, `fluxibri up` compiles the bindings automatically and the worker streams tokens locally.
