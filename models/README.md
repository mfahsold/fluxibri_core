# Model Downloads

Fluxibri ships no pretrained weights. Clone or mount models obtained from Hugging Face inside this folder.

## Phi-3 Mini (4-bit)
- Repository: [microsoft/Phi-3-mini-4k-instruct-gguf](https://huggingface.co/microsoft/Phi-3-mini-4k-instruct-gguf)

## Mistral 7B Instruct v0.2 (4-bit)
- Repository: [mistralai/Mistral-7B-Instruct-v0.2](https://huggingface.co/mistralai/Mistral-7B-Instruct-v0.2)

Use the helper script to download a model, e.g.:

```bash
poetry run python scripts/download_models.py mistralai/Mistral-7B-Instruct-v0.2 models/mistral
```

All models retain their original licenses and usage restrictions. Consult the linked model cards for details before deploying them.
