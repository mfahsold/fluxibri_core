title: "Axera Qwen3-0.6B"
summary: Instructions for sourcing the official Qwen3-0.6B axmodel package and wiring it into the Fluxibri stack.
updated: 2025-11-12
---

## Why this directory exists

`models/axera/qwen3-0.6b/` replaces the old broken symlink so the pre-commit symlink check passes and so we have a single, documented landing zone for Axera-format model assets. The directory stays in git with lightweight docs, while the actual `.axmodel` artifacts remain git-ignored.

## Authoritative sources

* **StackFlow AI model docs.** M5Stack documents the Axera builds of `llm-model-qwen3-0.6b-ax630c` (including the apt repository line and `.deb` download link).[^m5-doc]
* **Axera reference repo.** The `AXERA-TECH/Qwen3-Embedding-0.6B.axera` repository shows the unpacked directory layout (a tree of `qwen3_p128_l*_together.axmodel` files plus tokenizer weights) that Axera expects on-device.[^axera-embed]
* **Cluster pack-in (192.168.1.13).** The coordinator already has the official package staged under `/opt/m5stack/data/qwen3-0.6B-ax630c/` and a full Axera demo tree under `/mnt/fluxibri/fluxibri/models/Qwen3-0.6B/`.

## Download and sync workflow

1. Add the StackFlow APT repo/key (only needs to be done once per machine):

   ```bash
   echo "deb [signed-by=/etc/apt/keyrings/StackFlow.gpg] https://repo.llm.m5stack.com/m5stack-apt-repo jammy ax630c" | sudo tee /etc/apt/sources.list.d/ax630c.list
   sudo apt update
   sudo apt install llm-model-qwen3-0.6b-ax630c
   ```

2. On dev machines without the Axera hardware, pull the assets from the coordinator:

   ```bash
   rsync -av \
     codeai@192.168.1.13:/opt/m5stack/data/qwen3-0.6B-ax630c/qwen3_p128_l*_together.axmodel \
     models/axera/qwen3-0.6b/axmodel/

   rsync -av \
     codeai@192.168.1.13:/opt/m5stack/data/qwen3-0.6B-ax630c/{qwen3_post.axmodel,model.embed_tokens.weight.bfloat16.bin} \
     models/axera/qwen3-0.6b/

   rsync -av \
     codeai@192.168.1.13:/opt/m5stack/data/qwen3-0.6B-ax630c/tokenizer/ \
     models/axera/qwen3-0.6b/tokenizer/
   ```

3. Keep the subdirectories populated as follows:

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

> ℹ️  When deploying on the coordinator node (`raspiLlm8850`) we mount `/home/codeai/fluxibri_core/models/axera` into Kubernetes via the `axera-models` PV/PVC (`deploy/k3s/storage-axera-models.yaml`). Populate the directory above so the PVC exposes the exact structure the KubeAI model CR expects.

## Wiring the model into the KubeAI stack

1. Copy / rsync the extracted assets into this directory following the layout above. The gitignore rules ensure only docs stay tracked.
2. Expose the directory via `models/` volume mounts in your Axera worker manifest (e.g., set up a PVC called `axera-models` that points at `/models/axera` and mount it in the worker container).
3. Update the worker’s env to point at the new files:
   * `AXERA_MODEL_PATH=/models/axera/qwen3-0.6b/axmodel`
   * `AXERA_TOKENIZER_PATH=/models/axera/qwen3-0.6b/tokenizer`
4. Restart the worker pod so the env + volume mounts take effect.

Because StackFlow already publishes the same build via `apt install llm-model-qwen3-0.6b-ax630c`, no extra conversion is required; you only need to supply the `.axmodel` tree to the container runtime once the PVC is mounted.

## Verified runtime (192.168.1.13)

* Tokenizer: `/mnt/fluxibri/fluxibri/models/Qwen3-0.6B/qwen3_tokenizer_uid.py --host 0.0.0.0 --port 12345`
* Runtime: `run_qwen3_0.6b_int8_ctx_axcl_aarch64.sh` (ships with the Axera demo repo)
* Prompt / result log: `/tmp/qwen3_0.6b_run.log`

Excerpt from the latest run (haiku prompt, TTFT ≈ 350 ms):

```
prompt >> Write a haiku about Fluxibri
<think>

</think>

Fluxibri flows,
A whisper through the air,
And time bends.
```

Use the log file when copying snippets into release notes or regression reports so we can prove the NPU is healthy before/after changes.

[^m5-doc]: M5Stack, “Qwen3-0.6B” StackFlow model page (includes the Axera `.deb` plus context window/performance notes). https://docs.m5stack.com/en/stackflow/models/qwen3-0.6b
[^axera-embed]: AXERA-TECH, “Qwen3-Embedding-0.6B.axera” README describing the packaged `.axmodel` layout. https://github.com/AXERA-TECH/Qwen3-Embedding-0.6B.axera
