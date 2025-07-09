---
title: Model Pull Best Practices
summary: Tips for reliable downloads and efficient loading
updated: 2026-10-07
---

*A quick wingbeat fetches the right weights without fuss.*

This note lists best practices gathered from llama.cpp, Ollama and vLLM.

## Download and cache

Use `huggingface_hub.snapshot_download()` with `resume_download=True` to continue partial transfers. Set `HF_HUB_ENABLE_HF_TRANSFER=1` for faster throughput. Store files in `FLUXIBRI_MODEL_DIR` so multiple workers reuse the cache.

```go
func (m *ModelManager) Ensure(repo string) string {
    path := filepath.Join(m.dir, repo)
    if _, err := os.Stat(path); os.IsNotExist(err) {
        snapshot_download(repo, local_dir=path, resume_download=True)
    }
    return path
}
```

## Load with device_map

Transformers can automatically split weights across devices.

```go
model, err := hf.Load(repo, hf.WithDeviceMap("auto"))
if err != nil {
    return err
}
```

Half precision (`torch_dtype=float16`) or bitsandbytes quantisation keeps memory usage modest. The orchestrator registers each `LoadedModel` with its tokenizer so requests route smoothly.

