# Model Storage and Hardware Requirements

This folder stores quantized model weights downloaded via `download_models_env`.
The table below lists the typical RAM usage and disk space for each supported model.
Use these numbers as a baseline when sizing your nodes.

| Model | File (quantized) | Disk usage | Recommended RAM | CPU cores | GPU |
| --- | --- | --- | --- | --- | --- |
| **Phi-3 Mini (Q4)** | `phi3-mini-4bit.gguf` | ~2.4 GB | ≥8 GB | ≥4 | not required |
| **Mistral 7B Instruct (Q4)** | `mistral-7b-instruct-4bit.gguf` | ~4.1 GB | ≥12 GB | ≥8 | optional |

Phi‑3 Mini runs comfortably on a Raspberry Pi 5 or any recent laptop. Mistral 7B benefits from a
fast x86 CPU or a GPU with at least 7 GB of VRAM, though CPU inference works when enough
memory is available.

