---
title: "Qwen-Image-Layered Deployment"
updated: 2026-01-09
---

# Qwen-Image-Layered Deployment

This application runs the [Qwen-Image-Layered](https://github.com/QwenLM/Qwen-Image-Layered) model using a Gradio interface.

## Deployment Details

- **Image**: `registry.registry.svc.cluster.local:5000/inference-image-layered:latest`
- **Node**: `gpu-worker-amd` (AMD GPU)
- **Port**: 7869 (Service port 80)
- **Model Cache**: `/var/lib/llama-models/huggingface` (Host Path)

## Access

To access the web interface:

```bash
kubectl port-forward svc/inference-image-layered 7869:80
```

Then open `http://localhost:7869` in your browser.

## Notes

- The first run will take significant time to download the model weights (~GBs).
- The application requires an AMD GPU with ROCm support (configured via `/dev/kfd` and `/dev/dri` mounts).
- **Memory Warning**: The model loading process is extremely memory intensive. The deployment is configured with a **40Gi** memory limit. Ensure the node has sufficient free RAM.
