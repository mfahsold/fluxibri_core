---
title: "Axera Qwen3-0.6B"
summary: Instructions for sourcing the official Qwen3-0.6B axmodel package and wiring it into the Fluxibri stack.
updated: 2025-11-12
---

## Why this directory exists

`models/axera/qwen3-0.6b/` replaces the old broken symlink so the pre-commit symlink check passes and so we have a single, documented landing zone for Axera-format model assets. The directory stays in git with lightweight docs, while the actual `.axmodel` artifacts remain git-ignored.

## Where to download the axmodel package

* **StackFlow AI model docs.** M5Stack documents the Axera builds of `llm-model-qwen3-0.6b-ax630c` (including the official `.deb` download) on the StackFlow model page.[^m5-doc]
* **Axera reference repo.** The `AXERA-TECH/Qwen3-Embedding-0.6B.axera` repository shows the unpacked directory layout (a tree of `qwen3_p128_l*_together.axmodel` files plus tokenizer weights) that Axera expects on-device.[^axera-embed]

Download the `.deb` (or the precompiled archive from Axera’s GitHub release), extract it, and copy the resulting `*.axmodel` and `model.embed_tokens.weight.*` files under this directory. Because the repo ignores `*.axmodel`, you can keep large binaries locally without polluting git history.

## Recommended layout

```
models/axera/qwen3-0.6b/
├── README.md
├── tokenizer/
│   ├── tokenizer.json
│   └── vocab.json
├── weights/
│   ├── model.embed_tokens.weight.bfloat16.bin
│   └── model.embed_tokens.weight.npy
└── axmodel/
    ├── qwen3_p128_l0_together.axmodel
    ├── ...
    └── qwen3_post.axmodel
```

Use subfolders (`tokenizer/`, `weights/`, `axmodel/`) to keep the tree organized; KubeAI provisioning scripts can mount these paths directly into the Axera worker container.

## Wiring the model into the KubeAI stack

1. Copy the extracted assets into this directory following the layout above. The gitignore rules ensure only docs stay tracked.
2. Expose the directory via `models/` volume mounts in your Axera worker manifest (e.g., `deploy/k3s/worker-small.yaml`).
3. Update the worker’s env to point at the new files:
   * `AXERA_MODEL_PATH=/models/axera/qwen3-0.6b/axmodel`
   * `AXERA_TOKENIZER_PATH=/models/axera/qwen3-0.6b/tokenizer`
4. Restart the worker pod so the env + volume mounts take effect.

Because StackFlow already publishes the same build via `apt install llm-model-qwen3-0.6b-ax630c`, no extra conversion is required; you only need to supply the `.axmodel` tree to the container runtime.

[^m5-doc]: M5Stack, “Qwen3-0.6B” StackFlow model page (includes the Axera `.deb` plus context window/performance notes). https://docs.m5stack.com/en/stackflow/models/qwen3-0.6b
[^axera-embed]: AXERA-TECH, “Qwen3-Embedding-0.6B.axera” README describing the packaged `.axmodel` layout. https://github.com/AXERA-TECH/Qwen3-Embedding-0.6B.axera
