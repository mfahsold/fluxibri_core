---
title: "Orchestrator"
updated: 2026-01-09
---

# Orchestrator

See the [Quickstart section](../../1_tutorials/quickstart_tldr.md) for commands
that bring up the orchestrator as part of the development stack.

The **orchestrator** exposes several gRPC services and decides which
worker processes each job. It runs on port `9000` by default, retrieves
context from the [Retriever](Retriever.md) service, assembles the prompt
and then queues the work in Redis. The amount of context it asks for is
controlled by the `CTX_TOP_K` environment variable. See
[Environment Variables](../../3_reference/Environment_Variables_Complete.md) for a list of all orchestrator
variables.

The retriever now reports its availability via the gRPC health service
so the orchestrator can verify connectivity before sending requests.

The system prompt defaults to
`"Answer precisely based on the documents."`. Set `SYSTEM_PROMPT` in the
environment to override this text. A short pep talk can be injected with
`PEP_TALK` while `FANTASY_WORLD` adds an optional story frame before the
user query. Both values are read once when the orchestrator starts.

Press `Ctrl-C` or send `SIGTERM` to shut down the server cleanly.

# # Startup

The server now verifies connectivity before serving requests. On launch
the orchestrator pings Redis with a two-second timeout and refuses to
start if the check fails. The connection to the Retriever is opened with
`grpc.WithBlock()` so the process stops early when the address is
unreachable. This keeps errors obvious and avoids half-open services.

# # gRPC endpoints

-   **LLMService** -- main API for clients. Supports `Generate`,
    `GenerateStream`, `Transcribe`, `Ping` and `WakeWorker` RPCs.
-   **NodeRegistry** -- manage worker entries via `RegisterNode`,
    `ListNodes`, `Heartbeat`, `ActiveSince`, `UpdateHardwareInfo`,
    `GetHardwareInfo`, `ListHardwareInfo` and `DeleteNode`.
-   **BackchannelService** -- optional streaming RPC so workers can
    request extra context while generating an answer.
-   **APIFetcher** -- performs outbound HTTP requests for workers.

All services are defined in
[grpc_api.proto](https://github.com/mfahsold/fluxibri_core/blob/main/proto/fluxibri/orchestrator/grpc_api.proto).

# # Scheduling flow

1.  A `Generate` call creates a job with a UUID and optional context
    from the retriever.
2.  The orchestrator consults the [Node Registry](NodeRegistry.md) and
    selects a worker via the `scheduler` package. See [Weighted
    Scoring](../concepts/Scheduler.md#weighted-scoring) for an example
    of how nodes can be prioritised.
3.  Jobs are written to the Redis streams defined by `JOB_QUEUE_MICRO`,
    `JOB_QUEUE_SMALL`, `JOB_QUEUE_BIG` and, for audio, `JOB_QUEUE_VOICE`
    (defaults `jobs.micro`, `jobs.small`, `jobs.big`, `jobs.voice`).
4.  Workers read from their stream, process the prompt or audio request
    and push results back via `result:<job_id>` and `stream:<job_id>`.

Voice transcription uses the same pattern: `Transcribe` enqueues a
`voice.Job`, the voice worker normalises the audio, runs Whisper Mini
and streams JSON fragments (with `text`, `start`, `end`) on the job
channel while writing the final transcript to `result:<job_id>`.

If no suitable node is reported by the registry, the orchestrator falls
back to the energy mode when deciding the queue.

# # Energy mode

The environment variable `ENERGY_MODE` (set by the [Energy
Manager](../concepts/EnergyManager.md)) influences worker selection. In
`performance` mode the orchestrator prefers a GPU-equipped worker.
Otherwise it schedules jobs on the small worker.

Workers register themselves at startup and send periodic heartbeats so
the orchestrator can route jobs only to active nodes. \## RPC reflection

Service reflection is enabled by default so tools like `grpcurl` can
inspect the available RPCs:

``` bash
grpcurl -plaintext localhost:9000 list
```

# # Shutdown

Tiny wings deserve a smooth landing. When you end the orchestrator with
`Ctrl-C` or `SIGTERM`, the server's `Close` method tidies up the Redis
handle and retriever connection. The nest stays clean for the next
launch.

# # Monitoring

Fluttering requests leave tiny traces. Each RPC now passes through
logging and Prometheus interceptors so you can track method names,
latencies and status codes. Set `PROM_PORT` (default `8000`) and open
`http://localhost:$PROM_PORT/metrics` to scrape statistics for your
dashboards. Toggle the extra logging with `GRPC_LOGGING=0` if you want a
quieter run.

The interceptors add negligible overhead but shine a light on the
orchestrator's rhythm.

Set `ENABLE_PPROF=true` to expose Go's built‑in profiler on
`http://localhost:$PPROF_PORT/debug/pprof/` (default port `6060`). The
server only starts when this flag is present so production runs stay
lean.

# # Model Updates

The orchestrator refreshes configured models in the background. Define
sources and SHA256 sums via `MODELS_FILE` or the `*_MODEL_*` variables.
Every `MODEL_UPDATE_INTERVAL_SEC` seconds it calls `modelpull.Pull` and
replaces the target file atomically when the checksum matches. Set
`VERIFY_MODEL_HEADER=1` to validate the GGUF header. The current digest
and timestamp are available at
`http://localhost:$PROM_PORT/model_status`.

# # Secure Deployment

Sturdy nests keep the colony safe. The new [TLS
Architecture](../concepts/TLS_Architecture.md) sketch shows how
certificates link each service. Follow these steps to enable TLS in a
local setup:

1.  Execute `scripts/ops/setup_tls.sh [dir]`. It stores the files under
    `dir` (default `certs/`). Set `DAYS` to change the certificate
    lifetime. By default it writes `certs/orchestrator.crt`,
    `certs/orchestrator.key`, `certs/worker.crt` and `certs/worker.key`.

2.  Start the orchestrator with its certificate:

    ``` bash
    ./fluxibri orchestrator \
      --tls-cert certs/orchestrator.crt \
      --tls-key  certs/orchestrator.key
    ```

3.  Launch the retriever with a certificate:

    ``` bash
    ./fluxibri retriever \
      --tls-cert certs/orchestrator.crt \
      --tls-key  certs/orchestrator.key
    ```

4.  Launch each worker with the worker certificate:

    ``` bash
    ./fluxibri worker \
      --tls-cert certs/worker.crt \
      --tls-key  certs/worker.key
    ```

5.  Optionally supply `--client-ca` to the orchestrator to enforce mTLS.
    Use the same CA when generating your certificates.

Replace the generated files with CA-signed pairs for production. The
`scripts/ops/setup_tls.sh` helper is meant for local experiments and
short-lived clusters.

# # gRPC Credentials

*Tiny beaks pick at the handshake seeds.*

`NewServer` now expects a `grpc/credentials.TransportCredentials`
parameter. Pass the certificate pair you generated for TLS or opt for
`insecure.NewCredentials()` when running locally:

``` go
srv, err := orchestrator.NewServer(reg, insecure.NewCredentials())
```

**Takeaway:** Supply credentials explicitly and only rely on the
insecure variant on trusted networks.
