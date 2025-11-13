---
title: "Axera NPU Model Onboarding"
summary: "How we fetch, validate, and expose the Axera-packaged Qwen3 models inside the Fluxibri / KubeAI stack."
updated: 2025-11-12
---

## 1. Acquire the vendor package

1. Add the StackFlow apt repository/key (once per machine):
   ```bash
   sudo install -d -m 0755 /etc/apt/keyrings
   curl -fsSL https://repo.llm.m5stack.com/StackFlow.gpg | sudo tee /etc/apt/keyrings/StackFlow.gpg >/dev/null
   echo "deb [signed-by=/etc/apt/keyrings/StackFlow.gpg] https://repo.llm.m5stack.com/m5stack-apt-repo jammy ax630c" | \
     sudo tee /etc/apt/sources.list.d/ax630c.list
   sudo apt update
   ```
2. Install the model bundle plus shared libraries:
   ```bash
   sudo apt install lib-llm llm-model-qwen3-0.6b-ax630c
   ```
3. The package drops files under `/opt/m5stack/data/qwen3-0.6B-ax630c/` (axmodels + tokenizer) and `/opt/m5stack/share/` (runtime binaries) as documented by M5Stack.[^stackflow]

## 2. Sync assets into the repo / PVC

With the coordinator reachable as `codeai@192.168.1.13`, mirror the vendor files into the git-tracked landing zone:

```bash
# Axmodels (all 28 layers + post)
rsync -av codeai@192.168.1.13:/opt/m5stack/data/qwen3-0.6B-ax630c/qwen3_p128_l*_together.axmodel \
  models/axera/qwen3-0.6b/axmodel/
rsync -av codeai@192.168.1.13:/opt/m5stack/data/qwen3-0.6B-ax630c/qwen3_post.axmodel \
  models/axera/qwen3-0.6b/axmodel/

# Embedding weights + tokenizer
rsync -av codeai@192.168.1.13:/opt/m5stack/data/qwen3-0.6B-ax630c/model.embed_tokens.weight.bfloat16.bin \
  models/axera/qwen3-0.6b/weights/
rsync -av codeai@192.168.1.13:/opt/m5stack/data/qwen3-0.6B-ax630c/tokenizer/ \
  models/axera/qwen3-0.6b/tokenizer/
```

Keep the `axmodel/`, `tokenizer/`, and `weights/` folders intact—KubeAI PVCs mount the same structure into the axera-worker pod.

For >1B models (Qwen3-1.1B placeholder today) follow the same recipe using the Axera demo repos (e.g., `AXERA-TECH/Janus-Pro-1B.axera`) until an official Qwen package ships.[^janus]

## 3. Tokenizer + runtime smoke test (coordinator)

1. Start the tokenizer server provided in the Axera demo repo:
   ```bash
   cd /mnt/fluxibri/fluxibri/models/Qwen3-0.6B
   nohup python3 qwen3_tokenizer_uid.py --host 0.0.0.0 --port 12345 \
     > /tmp/tokenizer_uid.log 2>&1 &
   ```
2. Drive the Axera runtime over stdin to keep an audit trail:
   ```bash
   cd /mnt/fluxibri/fluxibri/models/Qwen3-0.6B
   printf "Write a haiku about Fluxibri\nq\n" \
     | ./run_qwen3_0.6b_int8_ctx_axcl_aarch64.sh \
     > /tmp/qwen3_0.6b_run.log 2>&1
   ```
3. Confirm TTFT / throughput from the log (latest run):
   ```
   Fluxibri flows,
   A whisper through the air,
   And time bends.
   ```
   Measured metrics: TTFT ≈ 346 ms, Avg throughput ≈ 13.9 tokens/s on the AX630C host.

## 4. Wire into KubeAI / Fluxibri

1. Label the node that has the Axera hardware so the custom resource profile can pin pods there:
   ```bash
   kubectl label nodes raspiLlm8850 axera.npu/enabled=true
   ```
2. Provision a hostPath-backed PV/PVC so the operator can mount the unpacked models:
   ```bash
   kubectl apply -f deploy/k3s/storage-axera-models.yaml
   ```
   This manifest pins `/home/codeai/fluxibri_core/models/axera` on node `raspiLlm8850`. Keep the directory populated with the files you rsynced in step 2 (e.g., `models/axera/qwen3-0.6b/axmodel/...`). If your cluster uses a different path or node hostname, edit the PV before applying.
3. Apply the resource profile + model CRs:
   ```bash
   kubectl apply -f deploy/k3s/kubeai-resource-profiles-enhanced.yaml
   kubectl apply -f deploy/k3s/kubeai-axera-models.yaml
   ```
   The manifests register two models (`qwen3-axera-0-6b`, `qwen3-axera-1-7b`) behind the new `axera-npu` profile. Scale them up only after the PVC is populated—the CRD is set to `autoscalingDisabled` to avoid accidental cold starts.

## References

[^stackflow]: M5Stack StackFlow documentation, “Qwen3-0.6B” (apt repo, context length, install command). https://docs.m5stack.com/en/stackflow/models/qwen3-0.6b
[^janus]: AXERA-TECH, “Janus-Pro-1B.axera” README (example of >1B Axera packaging and runtime workflow). https://github.com/AXERA-TECH/Janus-Pro-1B.axera
