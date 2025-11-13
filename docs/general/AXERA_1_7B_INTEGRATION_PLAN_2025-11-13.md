---
title: "Axera 1.7B Integration Plan – November 13, 2025"
summary: "Follow-up checklist to finish wiring the Axera Qwen3-1.7B worker into KubeAI + n8n."
updated: 2025-11-13
---

# 🎯 Objectives

1. Promote the `qwen3-axera-1-7b` KubeAI model from `replicas: 0` to an actively serving pod on `raspiLlm8850`.
2. Ensure the tokenizer + StackFlow runtime binaries live inside the PVC mount (`/home/codeai/fluxibri_core/models/axera/qwen3-1.7b`) with Axera SDK libraries copied to `lib/`.
3. Validate the end-to-end path (KubeAI OpenAI endpoint → n8n workflow) using `$env.KUBEAI_AXERA_MODEL`.

# ✅ Prereqs (confirm before starting)

- Latest `fluxibri-axera-worker:${TAG}` image pushed to `${REGISTRY}` (arm64 build if the cluster host is ARM).
- `axera-models` PVC bound and mounted on `raspiLlm8850`, containing:
  - `axmodel/` files (`qwen3_p128_l*_together.axmodel`, `qwen3_post.axmodel`)
  - `tokenizer/qwen3_tokenizer_uid.py`
  - `weights/model.embed_tokens.weight.bfloat16.bin`
  - `lib/{libax_engine.so,libax_sys.so,libax_interpreter.so}` (copied from StackFlow install)
- Node label `axera.npu/enabled=true` present on `raspiLlm8850`.

# 🧭 Action Plan

## 1. Publish worker image (30 min)

1. `./scripts/quickstart.sh --targets axera-worker` (build + tag).
2. `docker push ${REGISTRY}/fluxibri-axera-worker:${TAG}` (confirm multi-arch manifest).
3. `docker run --rm ${REGISTRY}/fluxibri-axera-worker:${TAG} ls /opt/axera-worker` (binary + `npu_process.py` present).

## 2. Prep tokenizer/runtime assets (20 min)

1. Rsync tokenizer + runtime binaries from `/mnt/fluxibri/fluxibri/models/Qwen3-1.7B/` to `models/axera/qwen3-1.7b/`.
2. Copy Axera SDK libs into `models/axera/qwen3-1.7b/lib/` and verify permissions (`chmod 644 *.so`).
3. Commit a `CHECKLIST_axera_assets.md` note (optional) so future rebuilds know which files live outside git.

## 3. Deploy KubeAI model (25 min)

1. `kubectl apply -f deploy/k3s/storage-axera-models.yaml` (if not already bound).
2. `kubectl apply -f deploy/k3s/kubeai-axera-models.yaml`.
3. `kubectl patch model qwen3-axera-1-7b -n kubeai-system --type merge -p '{"spec":{"replicas":1}}'`.
4. Watch pod logs:
   ```bash
   kubectl logs -f -n kubeai-system -l kubernetes.io/model=qwen3-axera-1-7b
   ```
   ✅ Expect tokenizer autostart + Axera runtime ready messages within ~2 minutes.

## 4. Functional validation (30 min)

1. Direct curl:
   ```bash
   curl -s http://kubeai.kubeai-system.svc.cluster.local/openai/v1/chat/completions \
     -H 'Content-Type: application/json' \
     -d '{"model":"qwen3-axera-1-7b","messages":[{"role":"user","content":"Hello from Axera!"}]}'
   ```
2. n8n workflow:
   - Use OpenAI Chat node with credential `KubeAI Local Models`.
   - Set `model` to `={{ $env.KUBEAI_AXERA_MODEL }}` (defaults to `qwen3-axera-1-7b`).
   - Execute and capture response latency.
3. Record metrics (TTFT, tokens/s) and append to `docs/how-to/deploy/Axera_NPU_Model_Onboarding.md`.

## 5. Wrap-up tasks (15 min)

- Update `CHANGELOG.md` under `[Unreleased]` with validation results + link to curl snippet.
- Flip `docs/general/backlog.md` item `AXERA_NPU_1_7B_READY` to `✔` once n8n + curl checks pass.
- Open question for tomorrow: do we keep `qwen3-axera-0-6b` scaled at 0 or remove the CR entirely?

# 🚨 Risks & Mitigations

| Risk | Mitigation |
|------|------------|
| Missing Axera SDK libs → runtime crashes | Verify `LD_LIBRARY_PATH` mount (`AXERA_LIBRARY_PATHS=/models/axera/qwen3-1.7b/lib`). |
| Tokenizer port clash | Override `AXERA_TOKENIZER_PORT` in the Model CR if port 12345 already in use. |
| PVC stale data | Re-run rsync from coordinator before scaling models; consider checksum log. |

# 📎 Follow-Up for Tomorrow

- Capture pod logs + metrics and drop them in `logs/axera/qwen3-1-7b/2025-11-13.log`.
- Extend n8n quick reference with sample workflow JSON if QA requests it.
- Decide whether to create a DaemonSet for tokenizer so multiple pods can reuse a shared service.
