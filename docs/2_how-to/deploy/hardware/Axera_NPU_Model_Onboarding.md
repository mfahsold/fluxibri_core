---
title: "Axera NPU Model Onboarding"
summary: "How we fetch, validate, containerize, and expose the Axera-packaged Qwen3 models inside the Fluxibri / KubeAI stack."
updated: 2025-12-17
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

### Preferred: `make axera-refresh`

The `axera-refresh` Make target wires the sync + validation scripts together so CI jobs (or humans) can refresh PVC payloads in one step:

```bash
make axera-refresh \
   AXERA_REMOTE=<user>@<CONTROL_PLANE_IP> \
   AXERA_BUNDLE=qwen3-0.6B-ax630c \
   AXERA_MODEL=qwen3-0.6b
```

### Sync runtime libs (required)

Axera runtime libraries must be available under `/model/lib` inside the worker pod.
Use the helper pod to pull the libs from the Axera node into the PVC:

```bash
./scripts/models/sync_axera_runtime_libs.sh --model qwen3-4b
```

This copies `libax*`, `libspdlog*`, and `libfmt*` from `/host/usr/lib/axcl` to
`/mnt/data/<model>/lib` on the PVC. Ensure the helper pod runs on the Axera node
(the manifest uses `axera.npu/enabled=true`).

If `libfmt` is not present under `/host/usr/lib/axcl`, rerun with
`--source-dir /host/usr/lib` to pull it from the base OS libs.


- `AXERA_REMOTE_ROOT` overrides the default `/opt/m5stack/data` on the remote host.
- `AXERA_COMPONENTS` lets you narrow the copy list (e.g., `axmodel,tokenizer`).
- Pass `AXERA_DRY_RUN=1` to surface rsync changes without writing to disk.
- Post-sync, the target automatically runs the strict validator for the model you just refreshed so CI can fail fast when assets are incomplete.

### Manual rsync (fallback)

With the coordinator reachable as `<user>@<CONTROL_PLANE_IP>`, you can still mirror the vendor files into the git-tracked landing zone directly:

```bash
# Axmodels (all 28 layers + post)
rsync -av <user>@<CONTROL_PLANE_IP>:/opt/m5stack/data/qwen3-0.6B-ax630c/qwen3_p128_l*_together.axmodel \
  models/axera/qwen3-0.6b/axmodel/
rsync -av <user>@<CONTROL_PLANE_IP>:/opt/m5stack/data/qwen3-0.6B-ax630c/qwen3_post.axmodel \
  models/axera/qwen3-0.6b/axmodel/

# Embedding weights + tokenizer
rsync -av <user>@<CONTROL_PLANE_IP>:/opt/m5stack/data/qwen3-0.6B-ax630c/model.embed_tokens.weight.bfloat16.bin \
  models/axera/qwen3-0.6b/weights/
rsync -av <user>@<CONTROL_PLANE_IP>:/opt/m5stack/data/qwen3-0.6B-ax630c/tokenizer/ \
  models/axera/qwen3-0.6b/tokenizer/
```

> Prefer automation whenever possible: the helper script `scripts/models/sync_axera_assets.sh`
> wraps the rsync calls above and enforces consistent folder layout. Example:
>
> ```bash
> ./scripts/models/sync_axera_assets.sh \
>   --remote <user>@<CONTROL_PLANE_IP> \
>   --bundle qwen3-0.6B-ax630c \
>   --model qwen3-0.6b
> ```
>
> - Add `--dry-run` to confirm permissions before copying.
> - Use `--components axmodel,tokenizer` when you only need a subset.
> - Point `--remote-root` to alternative install prefixes (defaults to `/opt/m5stack/data`).

Keep the `axmodel/`, `tokenizer/`, and `weights/` folders intact—KubeAI PVCs mount the same structure into the axera-worker pod.

For >1B models (Qwen3-1.1B placeholder today) follow the same recipe using the Axera demo repos (e.g., `AXERA-TECH/Janus-Pro-1B.axera`) until an official Qwen package ships.[^janus]

### Quick health check

After syncing, run the Axera asset validator to confirm every directory has the required payloads:

```bash
make axera-validate AXERA_MODELS="qwen3-0.6b qwen3-1.7b" AXERA_STRICT=1
```


- Use `AXERA_MODELS=""` (default) to scan every folder under `models/axera`.
- Set `AXERA_STRICT=0` when you only want a table output without failing the build.
- For bespoke workflows, the underlying Python script still supports `--json` for machine-readable reports.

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

   ```text
   Fluxibri flows,
   A whisper through the air,
   And time bends.
   ```
   Measured metrics: TTFT ≈ 346 ms, Avg throughput ≈ 13.9 tokens/s on the AX630C host.

## 4. Build + publish the `fluxibri-axera-worker` image

The Axera worker container now bundles the Go gRPC server **and** the Python
bridge (`npu_process.py`). The container expects the Axera assets to be mounted
under `/models/axera/**` and can optionally boot the tokenizer service inside
the pod.

1. Copy the Axera runtime libraries into the model tree (the pod mounts it
   read-only via PVC):

   ```text
   models/axera/qwen3-1.7b/lib/libax_engine.so
   models/axera/qwen3-1.7b/lib/libax_sys.so
   models/axera/qwen3-1.7b/lib/libax_interpreter.so
   ```

   > Store any additional `.so` files from `/opt/m5stack/share/` in the same
   > `lib/` folder; the worker loads runtime libs from `AXERA_LIBRARY_PATHS`
   > (default: `${AXERA_MODEL_DIR}/lib`).

2. Build and push the worker image (quickstart handles the buildx bake and
   tagging):

   ```bash
   ./scripts/quickstart.sh --targets axera-worker
   docker push ${REGISTRY}/fluxibri-axera-worker:${TAG}
   ```

   Or manually:

   ```bash
   docker buildx build \
     -f cmd/axera-worker/Dockerfile \
     -t ${REGISTRY}/fluxibri-axera-worker:${TAG} \
     --push .
   ```


3. Verify the image contains Python + the helper script:

   ```bash
   docker run --rm ${REGISTRY}/fluxibri-axera-worker:${TAG} \
     ls /opt/axera-worker
   # Expect: axera-worker, npu_process.py
   ```

4. Tokenizer runtime configuration:
   - `AXERA_TOKENIZER_USE_FAST` defaults to `0` so we run the pure-Python tokenizer, which is stable on arm64 even when the bundled `tokenizers` Rust wheel lags behind. Set it to `1` only after you refresh `/model/python_libs` with a modern wheel (>=0.20) and want the extra throughput.
   - `AXERA_TOKENIZER_ALLOW_SLOW_FALLBACK` keeps the startup resilient—when a fast tokenizer load explodes, the script automatically retries with `use_fast=False` and logs the downgrade.
   - Point Hugging Face’s cache to the PVC by adding `HF_HOME=/model/tokenizer/.cache` (preferred) plus `TRANSFORMERS_CACHE=/model/tokenizer/.cache`. This matches the caching guidance from Hugging Face’s installation docs.[^hf-cache]
   - Embedding metadata: the worker now auto-detects `tokens_embed_size` by dividing the `model.embed_tokens.weight.*` file size by `AXERA_TOKENS_EMBED_NUM` (default `151936`) and `AXERA_EMBED_DTYPE_BYTES` (default `2`, matching bfloat16). Override `AXERA_TOKENS_EMBED_SIZE` when porting models with custom dims, or bump `AXERA_EMBED_DTYPE_BYTES` if you swap to fp32/uint8 payloads.
   - Diagnostics: set `AXERA_DIAGNOSTICS=1` to log startup checks (asset paths, shard counts, library scan, `ldd` missing libs). Use `AXERA_DEBUG_SLEEP_SECONDS=5` to pause before launching the runtime for live inspection (e.g., `strace`).
5. **NPU preflight (mirrors `cmd/axera_gguf_inference.py`):** the updated `npu_process.py` now warms up the Axera firmware using the same strategies as the standalone AxeraEngine example (start `axcl_run_usrworker`, direct init, reset+init). Mount the Axera SDK headers/libs into the pod (e.g., bind `/home/<user>/ax-llm/build/msp_3.6.2/out` to `/axera-sdk`) and set:

   ```bash
   AXERA_SDK_ROOT=/axera-sdk
   AXERA_INIT_PRECHECK=1            # default, set 0 to skip
   AXERA_INIT_PRECHECK_STRICT=1     # optional: fail fast when preflight cannot compile
   AXERA_USRWORKER_CMD=/usr/bin/axcl/axcl_run_usrworker
   AXERA_USRWORKER_BINARY=/usr/bin/axcl/usrworker/sample_usrworker
   ```

   The helper compiles a tiny diagnostic (`AX_SYS_Init` → `AX_ENGINE_Init` → `AX_ENGINE_Deinit`) inside the container. Install `g++` in the base image (already baked into `fluxibri-axera-worker`) and ensure the SDK’s `include/` and `lib/` folders are world-readable. When strict mode is disabled, the worker logs a warning but still boots even if the SDK mount is missing.

6. **Hardware sanity checks (node + device):**

   ```bash
   kubectl get nodes -l axera.npu/enabled=true
   kubectl -n kubeai-system exec <axera-pod> -- ls /dev | grep -i axcl || true
   ```

## 5. Wire into KubeAI / Fluxibri

### 5.1 Register storage + models

1. Label the node that has the Axera hardware so the custom resource profile can pin pods there:

   ```bash
   kubectl label nodes raspiLlm8850 axera.npu/enabled=true
   ```

2. Provision the Axera model PVC (local-path) so KubeAI can mount the models:

   ```bash
   kubectl apply -f deploy/k3s/kubeai/models/pvc-axera-models.yaml
   ```

   The PVC uses `local-path` storage and will bind on the Axera node once a model
   pod is scheduled there. Keep the directory populated with the files you
   synced in step 2 (e.g., `models/axera/qwen3-0.6b/axmodel/...`).
3. Apply the model CRs (resource profiles are already in the Helm values):

   ```bash
   kubectl apply -f deploy/k3s/kubeai/kubeai-axera-models.yaml
   kubectl apply -f deploy/k3s/kubeai/models/qwen3-4b-axera.yaml
   ```

   The manifests register the Axera-backed models (`qwen3-axera-1-7b`, `qwen3-axera-4b`) behind the `axera-npu` profiles. Both CRDs inject the AXERA_* env vars so the container can find axmodels, weights, tokenizer, and runtime libraries. Scale `qwen3-axera-1-7b` to `replicas: 1` once the image is published:

   ```bash
   kubectl patch model qwen3-axera-1-7b -n kubeai-system --type merge -p '{"spec":{"replicas":1}}'
   kubectl logs -f -n kubeai-system -l kubernetes.io/model=qwen3-axera-1-7b
   ```


### 5.2 Validate end-to-end via KubeAI / n8n

1. Query the OpenAI endpoint directly:

   ```bash
   curl -s http://kubeai.kubeai-system.svc.cluster.local/openai/v1/chat/completions \
     -H "Content-Type: application/json" \
     -d '{
           "model": "qwen3-axera-1-7b",
           "messages": [{"role": "user", "content": "Why does Fluxibri care about Axera NPUs?"}]
         }' | jq '.choices[0].message.content'
   ```

2. In n8n, reference the built-in env var (updated ConfigMap):

   ```json
   {
     "model": "={{ $env.KUBEAI_AXERA_MODEL }}",
     "messages": [{"role":"user","content":"Status update?"}]
   }
   ```
3. Capture logs from the pod to confirm tokenizer startup + inference metrics.

## 6. Automate deployment and benchmarking

### 6.1 `make axera-kubeai`

The helper script `scripts/kubeai/axera_stack.sh` (exposed via `make axera-kubeai`) keeps day-two operations consistent:


```bash
# Apply PV + profiles + Model CRs
make axera-kubeai AXERA_CMD=deploy

# Scale the 1.7B worker up and wait for readiness
make axera-kubeai AXERA_CMD=scale-up AXERA_MODEL=qwen3-axera-1-7b

# Inspect status and stream logs when debugging
make axera-kubeai AXERA_CMD=status
make axera-kubeai AXERA_CMD=logs AXERA_ARGS="--since=10m"
```

- Override `KUBECTL`, `KUBEAI_NAMESPACE`, or `AXERA_WAIT_TIMEOUT` when working against non-default clusters.
- Set `AXERA_MODEL=<model-name>` to operate on alternative Axera CRs without duplicating manifests, and pair it with `KUBEAI_NAMESPACE=<ns>` when staging in another namespace.
- `AXERA_CMD=restart` performs a zero-downtime bounce (scale down → scale up) when the pod needs to reload tokenizer assets.
- The script automatically waits for deployments labelled `kubeai.org/model=<name>` so CI can block until the pod is healthy.

### 6.2 Log benchmark output after each scale-up

As soon as a model scales back to `replicas=1`, capture a short benchmark run and append the output to your ops log so regressions are obvious during incident review:

```bash
make axera-kubeai AXERA_CMD=benchmark \
   AXERA_ARGS="--endpoint http://kubeai.kubeai-system.svc.cluster.local/openai/v1 --iterations 3 --output-log logs/ops/axera/qwen3-axera-1-7b.jsonl" \
   AXERA_MODEL=qwen3-axera-1-7b
```

- The `--output-log` flag appends a JSON line per run (timestamp, avg latency, P95, throughput) so the ops journal stays structured—use `jq` to diff between days instead of parsing ANSI boxes.
- The log captures average + P95 latency plus tokens-per-second; review the history before modifying runtime flags.
- When multiple models share the PVC, run one benchmark per model and store them under `logs/ops/axera/<model>/...` for quick diffs.
- Use `AXERA_ARGS="--raw"` when you need full JSON artifacts (tokens usage, request IDs) for postmortems.

### 6.3 Benchmark via OpenAI-compatible endpoint

`scripts/kubeai/axera_benchmark.py` exercises the Axera tier through the same `/v1/chat/completions` API that Open WebUI and n8n use:

```bash
# 3-iteration benchmark against the cluster gateway (updates metrics in stdout)
make axera-kubeai AXERA_CMD=benchmark \
   AXERA_ARGS="--endpoint http://kubeai.kubeai-system.svc.cluster.local/openai/v1 --iterations 5 --max-tokens 256"
```

- Pass `--prompt` multiple times (or `--prompt-file prompts.txt`) to reproduce specific workloads.
- When the gateway requires authentication, set `--api-key $TOKEN` or export `KUBEAI_API_KEY`.
- Add `--raw` to capture the underlying JSON (usage counts, latencies) for dashboards.
- Add `--output-log <path>.jsonl` to persist summaries for SLO tracking; the helper creates parent directories automatically.

The script prints per-iteration latency + token throughput and summarizes average / P95 latency so regressions are obvious even when run from CI.

### 6.4 CI wiring for regression alerts

Once runners can reach the cluster endpoint, add a lightweight job (GitHub Actions, GitLab CI, Jenkins, etc.) that reuses the same helper script:

```yaml
- name: Axera benchmark
   env:
      AXERA_MODEL: qwen3-axera-1-7b
      KUBEAI_ENDPOINT: https://kubeai.example.com/v1
      KUBEAI_API_KEY: ${{ secrets.KUBEAI_TOKEN }}
   run: |
      make axera-kubeai AXERA_CMD=scale-up AXERA_MODEL=${AXERA_MODEL}
      make axera-kubeai AXERA_CMD=benchmark AXERA_ARGS="--iterations 3 --timeout 240"
```

- Fail the pipeline when latency exceeds your SLO (parse the summary with a tiny Python step) so rollouts halt automatically.
- Emit the benchmark summary to your monitoring system (e.g., pushgateway) to graph Axera performance next to CPU/GPU tiers.

## References

[^stackflow]: M5Stack StackFlow documentation, “Qwen3-0.6B” (apt repo, context length, install command). <https://docs.m5stack.com/en/stackflow/models/qwen3-0.6b>
[^janus]: AXERA-TECH, “Janus-Pro-1B.axera” README (example of >1B Axera packaging and runtime workflow). <https://github.com/AXERA-TECH/Janus-Pro-1B.axera>
[^hf-cache]: Hugging Face, “Transformers installation” (cache precedence & offline guidance). <https://huggingface.co/docs/transformers/main/en/installation>
