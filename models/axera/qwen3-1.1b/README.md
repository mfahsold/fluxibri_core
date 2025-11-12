---
title: "Axera Qwen3-1.1B"
summary: Placeholder instructions for slotting the larger Axera-packaged Qwen3 model into the repo once the `.axmodel` set is available.
updated: 2025-11-12
---

## Why keep an empty slot?

Axera’s public model catalog already includes >1B parameter `.axmodel` bundles (for example the Janus-Pro-1B demo repo ships twenty-four `llama_p640_l*_together.axmodel` shards plus the `llama_post.axmodel`).[^janus] The StackFlow/KubeAI roadmap calls for a heavier Qwen3 build (~1.1B parameters) for coding workloads, so we reserve a dedicated directory to drop that package without tripping the symlink checks again.

## Expected source of truth

* When M5Stack exposes the `llm-model-qwen3-1.1b-ax630c` `.deb`, download and extract it the same way as the 0.6B variant. We already have subfolders (`axmodel/`, `tokenizer/`, `weights/`) with `.gitkeep` files so the structure survives in git until those binaries arrive.
* Until that happens, you can experiment with Axera’s existing 1B-class releases (Janus-Pro-1B, InternVL2_5-1B-MPO) to validate KubeAI manifests and storage requirements.[^janus]
* The coordinator at `192.168.1.13` keeps WIP conversions under `/mnt/fluxibri/fluxibri/models/Qwen3-1.7B/`; once a Qwen3-1.1B package lands upstream, `rsync` from there into `models/axera/qwen3-1.1b/` the same way we do for the 0.6B tier.

## Suggested layout once the package lands

```
models/axera/qwen3-1.1b/
├── README.md
├── tokenizer/
├── weights/
└── axmodel/
```

Reuse the same env variables as the 0.6B deployment but point them at `/models/axera/qwen3-1.1b/...` and increase the worker resource requests accordingly (Axera’s 1B demos need more VNPU SRAM and DRAM headroom per their benchmarks). Add the `.axmodel` shards and tokenizer files locally—the `.gitignore` rules already exclude the binary payloads.

[^janus]: AXERA-TECH, “Janus-Pro-1B.axera” README (lists each `llama_p640_l*_together.axmodel` shard plus setup steps for the Axera VNPU). https://github.com/AXERA-TECH/Janus-Pro-1B.axera
