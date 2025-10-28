*A bright pulse of tokens, one packet at a time.*

This runbook walks through manual validation of Fluxibri's streaming
path while keeping the internal contract on gRPC. The procedure proves
that workers stream partial responses back to the orchestrator, covers
both the vLLM and bundled llama.cpp backends, and shows how operators
can observe each token in real time.

# # Prerequisites

-   Latest quickstart build
    (`./scripts/quickstart.sh --force-build --prebuild-all`).
-   **Either** a local vLLM deployment **or** the default llama.cpp
    workers:
    - vLLM: install locally (`pip install vllm`) or run via Docker.
        The vLLM OpenAI-compatible server exposes streaming completions
        when requests set `stream=true`.[^1]
    - llama.cpp: the `worker_micro` container ships with TinyLlama and
        streams tokens without additional setup; larger tiers require
        the referenced GGUF models under `models/`.
-   `grpcurl` 1.9+ on the client workstation for invoking streaming
    RPCs.[^2]
-   `.env` (or `.env.local`) configured with diagnostic overrides:
    - vLLM path: set `FLUXIBRI_BACKEND=vllm`,
        `VLLM_ENDPOINT=http://localhost:8000`.
    - LocalAI path (default): leave `FLUXIBRI_BACKEND=localai` and
        ensure the LocalAI container is running with a reachable model
        (default `phi-2`).
    - llama.cpp path: set `FLUXIBRI_BACKEND=llama.cpp` and ensure at
        least one worker tier has a valid model path,
        e.g. `worker_micro` → TinyLlama.
-   Temporarily set `LOG_TOKEN_STREAM=1` to surface per-token logging
    (disable when finished).
-   GPU drivers configured for CUDA when serving the default Llama 3.1
    8B model; adjust sampling parameters if you run a smaller
    CPU-friendly model.

> **NOTE:** Remember to disable `LOG_TOKEN_STREAM` after diagnostics to
> keep production logs concise.

# # 1. Pick your backend

# ## Option A --- Launch the vLLM server

Start a dedicated terminal and run one of the following commands.

``` bash
# Native install
vllm serve meta-llama/Llama-3.1-8B-Instruct \
  --host 0.0.0.0 \
  --port 8000 \
  --tensor-parallel-size 1 \
  --dtype auto \
  --gpu-memory-utilization 0.9 \
  --max-model-len 8192 \
  --enable-log-requests
```

or

``` bash
# Docker (GPU)
docker run --rm --gpus all -p 8000:8000 \
  -e VLLM_USE_MODELSCOPE=0 \
  vllm/vllm-openai:latest \
  --model meta-llama/Llama-3.1-8B-Instruct \
  --host 0.0.0.0 \
  --port 8000 \
  --tensor-parallel-size 1 \
  --max-model-len 8192
```

Wait for the log line `Application startup complete.` before proceeding.

# ## Option B --- Use bundled llama.cpp workers

Skip the vLLM launch and rely on the built-in llama.cpp workers. When
you need the highest assurance that at least one worker will respond,
use the `micro` tier (TinyLlama) because its model ships with the
repository. Larger tiers require the corresponding GGUF files under
`models/`.

# ## Install the `worker_small` GGUF (recommended)

Provision the Phi-3.5 Mini GGUF so the default `assistant` role (which
targets `worker_small`) can stream without overrides.

``` bash
# 1. Ensure your Hugging Face token is available
export HF_TOKEN="hf_xxx"                       # skip if already set or stored via huggingface-cli

# 2. Download models specified in .env/.env.local (includes SMALL_MODEL_REPO)
./fluxibri model env --download

# 3. Verify the GGUF landed where Fluxibri expects it
./fluxibri env export --all | grep SMALL_MODEL_PATH
ls -lh "$HOME/fluxibri-models/phi-3.5-mini-instruct/Phi-3.5-mini-Instruct-Q4_K_M.gguf"
```

If you keep models in a custom cache directory, replace the final `ls`
path with the location printed by the `SMALL_MODEL_PATH` line. Once the
file exists, rerun the streaming check with `"role": "assistant"` to
validate the `worker_small` tier. If `./fluxibri model env --download`
reports a 404, confirm that `SMALL_MODEL_REPO` points to
`lm-kit/phi-3.5-mini-3.8b-instruct-gguf` (or another repo that actually
contains `Phi-3.5-mini-Instruct-Q4_K_M.gguf`). Update the value in
`.env` or `.env.local`, then rerun the download command.

``` bash
# 4. Mount the GGUF where docker-compose expects it (host → container)
mkdir -p models/phi-3.5-mini-instruct
ln /home/matthias/fluxibri-models/phi-3.5-mini-instruct/Phi-3.5-mini-Instruct-Q4_K_M.gguf \
  models/phi-3.5-mini-instruct/Phi-3.5-mini-Instruct-Q4_K_M.gguf
# restart the stack so worker_small reloads the weights
./fluxibri up --quick
```

Compose bind-mounts `./models` into `/models` for every worker
container. Placing the GGUF (or a hard link) inside
`models/phi-3.5-mini-instruct/` keeps `worker_small` in sync with the
PRD's cascade architecture, where the small tier must always be ready
for escalation from micro jobs. After the restart, re-run the streaming
check with `"role": "assistant"`; you should now see live chunks without
needing the micro override.

# ## Install the `worker_big` GGUF (new default behaviour)

The big-tier worker (`worker_big`) now launches automatically with the
default `single` compose profile so the cascade always has a
high-capacity endpoint available. Provision the Mistral-7B GGUF before
running streaming checks that escalate beyond the small tier:

``` bash
# 1. Download the model referenced by BIG_MODEL_REPO/BIG_MODEL_PATH
./fluxibri model env --download --models big

# 2. Hard-link the GGUF into the compose-mounted models directory
mkdir -p models/mistral-7b-instruct-v0.2
ln /home/matthias/fluxibri-models/mistral-7b-instruct-v0.2/mistral-7b-instruct-v0.2.Q4_K_M.gguf \
  models/mistral-7b-instruct-v0.2/mistral-7b-instruct-v0.2.Q4_K_M.gguf

# 3. Restart the stack so worker_big reloads the weights
./fluxibri up --quick
```

After the restart, verify the worker registered successfully:

``` bash
docker logs compose-worker_big-1 --tail 20 | grep RegisterNode
```

If the log shows a successful registration and no GGUF path errors, the
big tier is ready for PRD-aligned cascade tests (e.g., scenario prompts
that require large-context reasoning or higher-quality completions).

You can also confirm the compose profile change without attaching to
logs:

``` bash
docker compose \
  --env-file deploy/compose/.env.runtime \
  -f deploy/compose/simple-compose.yml \
  -f deploy/compose/docker-compose.override.yml \
  --profile single ps worker_big
```

The status column should report `healthy` once the GGUF is in place. A
missing container indicates the profile overrides or model paths are out
of sync.

# # 2. Prepare the Fluxibri stack

1.  Export diagnostics overrides (optional):

    ``` bash
    export LOG_TOKEN_STREAM=1
# For vLLM (Option A):
      export FLUXIBRI_BACKEND=vllm
      export VLLM_ENDPOINT=http://localhost:8000
# For llama.cpp (Option B) you can leave FLUXIBRI_BACKEND unset or set it to llama.cpp explicitly.
    ```

2.  Start the stack with quick mode:

    ``` bash
    ./fluxibri up --preflight --quick
    ```

3.  Confirm all containers are healthy via the TUI or
    `docker ps --format '{{.Names}} {{.Status}}'`.

# # 3. Verify the gRPC surface

List available orchestrator methods to confirm the server is reachable
and reflection data is loaded:

``` bash
grpcurl -plaintext localhost:9000 list fluxibri.orchestrator
```

Ensure `fluxibri.orchestrator.LLMService` and `GenerateStream` appear in
the output.

# # 4. Exercise server-streaming via gRPC

Invoke `GenerateStream` with `grpcurl` and watch the incremental JSON
payloads. gRPC guarantees message ordering for each stream, so the
chunks arrive in the sequence produced by the worker.[^3]

``` bash
grpcurl -plaintext -d '{
  "prompt": "Explain why warp-core compression lowers token latency.",
  "max_tokens": 64,
  "temperature": 0.7,
  "role": "assistant"
}' localhost:9000 fluxibri.orchestrator.LLMService/GenerateStream
```

Expected behaviour:

-   `grpcurl` prints each `GenerateResponse` message as a separate JSON
    document (`{"outputText":"...","eos":false}`) while the request is
    in flight.
-   The final message includes `"eos": true` and an empty `outputText`
    suffix.
-   No retries occur unless the orchestrator logs backoffs or fallbacks.
-   If you need to force the TinyLlama-backed micro tier (for example
    when larger GGUF files are absent), set `"role": "micro"` in the
    request payload. The orchestrator routes the streaming job to
    `worker_micro`, which ships with a bundled model.

# # 5. Observe worker token streaming

Open a second terminal to follow the worker logs. With
`LOG_TOKEN_STREAM=1`, every emitted chunk is logged as it streams
through Redis Pub/Sub.

``` bash
docker logs -f compose-worker_micro-1 | grep --line-buffered "token emit"
```

Each log entry resembles:

    {"level":"info","msg":"token emit","job_id":"job-123","chunk":"warp-core compression"}

The timestamps let you correlate worker emissions with gRPC client
receipts to ensure there is no unexpected buffering in the orchestrator.

# # 6. Validate via CLI (optional)

The CLI uses the same gRPC surface. Run:

``` bash
./fluxibri ask --max-tokens 64 "Show me streaming evidence"
```

Watch the terminal for token-by-token output, and confirm the worker
logs align with CLI streaming. This provides an end-user perspective on
the same pipeline.

# # 7. Clean up

1.  Stop the stack: `./fluxibri down`
2.  Stop the vLLM server (`Ctrl+C` or `docker stop`).
3.  Unset diagnostics overrides if you exported them globally.

``` bash
unset LOG_TOKEN_STREAM FLUXIBRI_BACKEND VLLM_ENDPOINT
```

# # Troubleshooting tips

# # 8. Next steps toward PRD alignment

-   Add an automated smoke test that exercises the micro → small → big
    cascade to guard against profile regressions (mirrors PRD §3.2
    escalation rules).

-   Restore the latent pico worker by downloading the referenced ONNX
    bundle and verifying the Redis registration heartbeat
    (`./fluxibri worker status --tier pico`).

-   Update the PRD validation checklist with explicit
    `./fluxibri ask --tier big` scenarios so QA covers the new default
    profile behaviour.

-   If `grpcurl` immediately returns EOF, verify the orchestrator logs
    for TLS or authentication errors and ensure you passed `-plaintext`
    when running without TLS.

-   Long pauses between chunks usually indicate that vLLM is still
    decoding; check the vLLM server logs for GPU throttling or KV cache
    warnings.

-   When `GenerateStream` aborts with `DEADLINE_EXCEEDED`, adjust
    `ASK_TIMEOUT` in `.env` or pass a higher deadline via `grpcurl -d`
    (set `timeout` on the request if the proto evolves).

-   If the stream hangs while workers emit `token emit` logs, make sure
    the selected tier actually has the referenced model file. For
    example, `worker_small` defaults to
    `/models/phi-3.5-mini-instruct/Phi-3.5-mini-Instruct-Q4_K_M.gguf`.
    Either add that GGUF under `models/` or target the `micro` tier by
    setting `"role": "micro"` in the request.

-   When using TLS (default Compose setup), supply
    `-cacert certs/ca.crt -cert certs/worker.crt -key certs/worker.key`
    to `grpcurl`. Failing to provide the client certificate keeps the
    stream open but mTLS prevents the server from sending data.

-   If you switched `LOG_TOKEN_STREAM=1` on for diagnostics, remember to
    unset it after the session to keep production logs lean.

[^1]: vLLM exposes streaming responses on its OpenAI-compatible server;
    see the official documentation for supported parameters and
    streaming behaviour ([vLLM OpenAI-Compatible
    Server](https://docs.vllm.ai/en/latest/serving/openai_compatible_server.html)).

[^2]: gRPC server-streaming RPCs deliver messages sequentially over a
    single stream; consult the core concepts guide for ordering and
    lifecycle guarantees ([gRPC Core
    Concepts](https://grpc.io/docs/what-is-grpc/core-concepts/)).

[^3]: gRPC server-streaming RPCs deliver messages sequentially over a
    single stream; consult the core concepts guide for ordering and
    lifecycle guarantees ([gRPC Core
    Concepts](https://grpc.io/docs/what-is-grpc/core-concepts/)).
