---
title: Model Pull Best Practices
summary: This guide has been consolidated into the Model Management Guide.
updated: 2025-10-01
---

# Model Pull Best Practices → Model Management Guide

**This document has been merged into the comprehensive [Model Management Guide](Model_Management.md).**

## Quick Links

- **Full Model Guide**: [Model_Management.md](Model_Management.md)
- **Best Practices Section**: [Model_Management.md#best-practices](Model_Management.md#best-practices)
- **Download Best Practices**: [Model_Management.md#download-best-practices](Model_Management.md#download-best-practices)
- **Loading Best Practices**: [Model_Management.md#loading-best-practices](Model_Management.md#loading-best-practices)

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

