---
title: "Axera Benchmark Matrix"
summary: "Repeatable matrix for comparing Axera axmodels and runtime feature flags inside Fluxibri/KubeAI."
updated: 2025-11-18
---

This playbook defines a repeatable benchmark matrix so we can compare Axera
axmodels (0.6B vs 1.7B today) under multiple runtime configurations. Running
the full matrix after every image or PVC refresh helps us detect regressions in
init time, tokenizer behavior, and throughput before users notice.

## Prerequisites

1. Axera models are already mirrored under `models/axera/**` and exposed
   through the `axera-models` PVC (`make axera-refresh` + `make axera-kubeai AXERA_CMD=deploy`).
2. `kubectl` access to the cluster namespace (defaults to `kubeai-system`).
3. The helper scripts located under `scripts/kubeai/`:
   - `axera_stack.sh` for scale/log/benchmark orchestration.
   - `axera_patch_env.sh` (added alongside this doc) for quick `spec.env` patches.
4. Gateway reachability from your shell so `axera_benchmark.py` can hit the
   `/v1/chat/completions` endpoint (see the port-forward recipe below when
   running from outside the cluster network).
5. Optional: set `KUBEAI_API_KEY` if the gateway enforces auth; the benchmark
   helpers automatically reuse it.

### Accessing the gateway from outside the cluster

Cluster-local DNS names (e.g., `kubeai.kubeai-system.svc.cluster.local`) only
resolve inside the Kubernetes network. When you launch the benchmark from your
laptop or another host on the LAN, open a port-forward to the gateway first and
point the script at `localhost`:

```bash
kubectl -n kubeai-system port-forward svc/kubeai-gateway 8100:80
```

Leave the port-forward running in one terminal, then set
`AXERA_ARGS="--endpoint http://127.0.0.1:8100/openai/v1 …"` (or export
`KUBEAI_ENDPOINT=http://127.0.0.1:8100/openai/v1`). If you prefer to keep
traffic inside the cluster, run `axera_benchmark.py` from a throwaway pod via
`kubectl run --rm -it tooling --image=<image> -- bash` and execute the script
there so DNS works automatically.

## Matrix definition

### Models under test

| Model CR name      | Axera bundle | Typical use case                        | Notes                       |
| ------------------ | ------------ | --------------------------------------- | --------------------------- |
| `qwen3-axera-0-6b` | Qwen3-0.6B   | Latency-sensitive, <256 token responses | Always-on (minReplicas=1)   |
| `qwen3-axera-1-7b` | Qwen3-1.7B   | Higher quality answers, <=512 token ctx | Scale to zero between tests |

### Feature sets

The scenarios below toggle only a few environment variables so we can isolate
their impact. Apply them on top of the base manifest (`kubeai-axera-models.yaml`).

| Feature ID           | Description                                                                | Env overrides                                                                                                                                                                 |
| -------------------- | -------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `baseline`           | Default pod behavior from the manifest.                                    | `AXERA_AUTOSTART_TOKENIZER=1`, `AXERA_INIT_PRECHECK=1`, `AXERA_INIT_PRECHECK_STRICT=0`, `AXERA_USE_MMAP=1`                                                                    |
| `strict-preflight`   | Force AxeraInitializer to fail-fast when SDK headers/libs are missing.     | `AXERA_INIT_PRECHECK=1`, `AXERA_INIT_PRECHECK_STRICT=1`                                                                                                                       |
| `mmap-disabled`      | Run without `mmap` to confirm behavior on filesystems that disallow remap. | `AXERA_USE_MMAP=0`                                                                                                                                                            |
| `external-tokenizer` | Skip the in-pod tokenizer and hit the shared tokenizer service instead.    | `AXERA_AUTOSTART_TOKENIZER=0`, `AXERA_TOKENIZER_HOST=tokenizer.kubeai-system.svc.cluster.local`, `AXERA_TOKENIZER_URL=http://tokenizer.kubeai-system.svc.cluster.local:12345` |

You can extend the matrix with additional knobs (e.g., `AXERA_LIVE_PRINT=0`,
`AXERA_DEVICE_IDS="0,1"`) by adding new feature IDs that reuse the same flow.

Running every model against every feature set currently yields eight scenarios.
Persist the results under `logs/ops/axera/<model>/<feature>.jsonl` for easy diffs.

## Running a scenario

1. **Patch the env vars** for the model under test:

   ```bash
   scripts/kubeai/axera_patch_env.sh qwen3-axera-1-7b AXERA_USE_MMAP=0
   ```

   Add multiple `KEY=VALUE` pairs for the feature you selected (see table). The
   helper emits the exact `kubectl patch` it used so you can audit changes.

2. **Bounce the pod** so the new env vars take effect:

   ```bash
   AXERA_MODEL=qwen3-axera-1-7b make axera-kubeai AXERA_CMD=restart
   ```

   The make target wraps `axera_stack.sh`, waits for rollout completion, and
   surfaces logs if readiness fails. When the controller never creates a
   Deployment, rerun `AXERA_CMD=status` to dump the Model conditions and inspect
   the controller logs via `kubectl -n kubeai-system logs -l app=kubeai-controller`.

3. **Run the benchmark** and append a structured log:

   ```bash
   AXERA_MODEL=qwen3-axera-1-7b make axera-kubeai AXERA_CMD=benchmark \
     AXERA_ARGS="--endpoint http://kubeai.kubeai-system.svc.cluster.local/openai/v1 \
                 --iterations 5 --max-tokens 256 \
                 --output-log logs/ops/axera/qwen3-axera-1-7b/mmap-disabled.jsonl"
   ```

   Adjust `--iterations` upward for more stable percentiles. The helper prints
   per-iteration latency plus an ANSI summary block and writes a JSON line with
    averages to the provided log file. When using the port-forward from the
    previous section, change `--endpoint` to `http://127.0.0.1:8100/openai/v1` so
    the requests stay on localhost.

4. **Record metadata**: add a short note (git commit, image tag, PVC version, and
   tokenizer mode) next to the log entry so regressions can be traced back to
   the exact build.

## Reviewing results

1. **Quick sanity check**: use `jq` to convert the JSON log to a compact table.

   ```bash
   jq -r '[.timestamp, .model, .avg_latency_sec, .p95_latency_sec, .avg_speed_tok_s] | @tsv' \
     logs/ops/axera/qwen3-axera-1-7b/mmap-disabled.jsonl
   ```

2. **Compare feature sets** by pivoting the log dir. Example (bash):

   ```bash
   for feature in baseline strict-preflight mmap-disabled external-tokenizer; do
     file="logs/ops/axera/qwen3-axera-1-7b/${feature}.jsonl"
     [[ -f "$file" ]] || continue
     latest=$(tail -n1 "$file")
     printf "%s\t%s\t%s\n" "$feature" "$(jq -r '.avg_latency_sec' <<<"$latest")" "$(jq -r '.avg_speed_tok_s' <<<"$latest")"
   done | column -t
   ```

3. **Update dashboards**: feed the JSON lines into whatever monitoring pipeline
   you prefer (Prometheus pushgateway, Loki, etc.) so you can graph TTFT and
   throughput trends over time.

## Tips

- When `strict-preflight` fails, inspect `/tmp/axera_initializer*.log` inside the
  pod; the helper keeps recent compiler output there.
- `external-tokenizer` assumes a singleton tokenizer Deployment already exposes
  `tokenizer.kubeai-system.svc.cluster.local:12345`. If you rely on a different
  address or TLS, change the env overrides accordingly.
- Keep the PVC cleaned up between runs; stale `.axmodel` files can skew mmap
  timings when the kernel page cache is saturated.
- For longer prompts, pass `--prompt-file prompts/axera-load.txt` to stress test
  the tokenizer and confirm the feature flags behave under higher token counts.
- DNS failures such as `Name or service not known` indicate you’re outside the
   cluster network—use the port-forward recipe above or run the benchmark from a
   pod so `*.svc.cluster.local` addresses resolve.
