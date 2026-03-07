---
title: "Node Registry"
updated: 2026-01-09
---

# Node Registry

The orchestrator keeps a roster of workers so it can route jobs to the
right node. Each entry captures the node name, IP, MAC (optional), tier,
advertised models, supported backends, and whether warm caches are
ready. Hardware information is tracked alongside the roster and exposed
via the same gRPC service.

# # Backends

Set `NODE_REGISTRY_BACKEND` to choose where the registry is stored:

-   `redis` -- recommended for distributed and production deployments.
    Entries live in Redis with per-node TTLs that heartbeats refresh
    automatically. The orchestrator, scheduler and workers share the
    same Redis deployment they already use for queues and context
    indices.
-   `file` -- the legacy local fallback (default). The registry persists
    to `infra/nodes.yaml`, and hardware details land in
    `infra/hardware.yaml`.

Heartbeats expire after 45 seconds unless you override the duration with
`NODE_REGISTRY_TTL_SEC` (seconds) or `NODE_REGISTRY_TTL` (Go duration
strings such as `90s`). Both backends continue to validate duplicate
IP/MAC pairs and surface errors through the gRPC API.

# ## Redis backend (recommended)

With `NODE_REGISTRY_BACKEND=redis` the service writes each node to a
hash key `node:<name>`, stores the latest heartbeat timestamp, and sets
a TTL key `node:<name>:hb`. The helper hashes `node:ips` and `node:macs`
prevent duplicate addresses, while hardware payloads are cached under
`hardware:<name>`. Heartbeats refresh both the TTL and the stored
`last_seen` value so `ActiveSince` queries reflect real activity.

To tune expiry you can add the following to your `.env`:

``` bash
NODE_REGISTRY_BACKEND=redis
NODE_REGISTRY_TTL_SEC=90
```

Hardware updates remain available via
`GetHardwareInfo`/`ListHardwareInfo`; the data is stored as JSON blobs.
Use `redis-cli --scan --pattern 'node:*'` when you need to inspect the
live state for debugging.

# ## File backend (local fallback)

When `NODE_REGISTRY_BACKEND=file` (default), the orchestrator reads
`infra/nodes.yaml`, mirrors the content in memory, and watches the file
for changes. Hardware details stay in `infra/hardware.yaml`. Go 1.24's
Swiss Table implementation keeps the in-memory maps fast even as the
inventory grows. Entries removed from the YAML vanish on the next reload
and parse errors identify the offending file.

The expected YAML format looks like this (each worker binds to its own
loopback address in the example):

``` yaml
orchestrator:
  ip: 127.0.0.1
  mac: "00:28:F8:A6:F4:50"
worker_small:
  ip: 127.0.0.2
  mac: "54:E1:AD:0C:06:BE"
  tier: small
  models:
    - phi-3.5-mini
  backends:
    - llama
  warm_cache: true
worker_big:
  ip: 127.0.0.3
  mac: "04:7B:CB:C4:C2:2C"
  tier: big
  models:
    - llama-3-70b
  backends:
    - llama
    - tensorrt
context_builder:
  ip: 127.0.0.4
  mac: "2C:CF:67:E3:FA:BA"
energy_manager:
  ip: 127.0.0.5
  mac: "00:11:22:33:44:55"
```

The `mac` field is optional---leave it blank (`mac: ""`) if a device
lacks a reliable address. `tier` identifies the scheduling class
(`pico`, `micro`, `small`, `big`, `large`, ...), `models` lists the
primary weights staged on the node, and `warm_cache` advertises whether
the model and retrieval caches are ready.

You can adjust the file locations with the following `.env` entries:

``` bash
NODES_FILE=/home/user/custom_nodes.yaml
HARDWARE_FILE=/home/user/hardware.yaml
```

Run `go run ./scripts/validate_nodes.go` (the same check used by
`fluxibri devstack`) to catch duplicate IPs or MACs before restarting
the stack.

Each worker still connects to the orchestrator via `ORCHESTRATOR_HOST`
and `ORCHESTRATOR_GRPC_PORT`. When multiple workers share a machine,
assign unique loopback aliases via `NODE_IP` so the orchestrator can
distinguish them. Override the default binary name with `WORKER_NAME` if
you want human-friendly entries in either backend.

# # gRPC API

-   `RegisterNode` creates a node entry with name, IP, MAC, tier, models
    and warm-cache flags.
-   `ListNodes` returns all stored entries.
-   `Heartbeat` refreshes the `last_seen` timestamp of a node (kept only
    in memory).
-   `ActiveSince` returns all nodes seen within the given duration.
-   `UpdateHardwareInfo` stores optional hardware details for a node and
    persists them in `infra/hardware.yaml`. See [Hardware
    Inventory](HardwareInventory.md) for example collection commands.
-   `GetHardwareInfo` retrieves that information.
-   `ListHardwareInfo` returns all stored hardware information keyed by
    node name.
-   `DeleteNode` removes a node from the registry **and clears its
    hardware entry in both YAML files.**

Looking for practical commands to capture these details? The
[HardwareInventory.md](HardwareInventory.md) guide explains the
collection workflow.

Duplicate IP or MAC addresses are rejected. Use unique values for each
node or call `DeleteNode` before re-registering an entry. Before
restarting the stack you can run a quick check:

``` bash
go run ./scripts/validate_nodes.go
```

`fluxibri devstack` runs the same validation automatically and aborts if
duplicates are found. You can adjust the path via the `NODES_FILE`
environment variable, e.g. in the `.env`:

``` bash
NODES_FILE=/home/user/custom_nodes.yaml
HARDWARE_FILE=/home/user/hardware.yaml
```

A short `grpcurl` call registers a node and then lists it:

``` bash
grpcurl -plaintext -d '{"name":"node1","ip":"127.0.0.2","mac":"AA:BB:CC:DD:EE:01","tier":"micro","models":["tinyllama"],"warm_cache":true}' \
  localhost:9000 fluxibri.orchestrator.NodeRegistry/RegisterNode
grpcurl -plaintext localhost:9000 fluxibri.orchestrator.NodeRegistry/ListNodes
grpcurl -plaintext -d '{"seconds":60}' \
  localhost:9000 fluxibri.orchestrator.NodeRegistry/ActiveSince
grpcurl -plaintext localhost:9000 fluxibri.orchestrator.NodeRegistry/ListHardwareInfo
grpcurl -plaintext -d '{"name":"node1"}' \
  localhost:9000 fluxibri.orchestrator.NodeRegistry/DeleteNode
```

Deleting a node also clears its hardware entry from
`infra/hardware.yaml`, so any subsequent `ListHardwareInfo` call will no
longer show that data.

Install the tool with `sudo snap install grpcurl` or download a release
from the [grpcurl GitHub
repository](https://github.com/fullstorydev/grpcurl).

# ## Scheduling

The orchestrator consults the registry to pick an active worker.
Built-in policies map request roles to preferred tiers (for example
`voice` -\> `pico`/`micro`, `science` -\> `big`) and require warm caches
or specific model tags when needed. `ENERGY_MODE=performance` lifts the
preferred tiers toward GPU nodes, while `ENERGY_MODE=eco` keeps work on
`micro` nodes unless they are saturated. When none of the policy filters
matches, the scheduler falls back to the previous GPU/CPU heuristic so
work still progresses. The selected node then decides whether the data
is written to the Redis streams configured by `JOB_QUEUE_BIG` or
`JOB_QUEUE_SMALL`. See [Orchestrator overview](Orchestrator.md) for
details on the RPC endpoints and scheduling logic.

# # Worker auto-registration

Go workers register themselves at startup. Registration now retries with
a short exponential backoff so nodes survive orchestrator restarts and
slow boots. Tier, models, backends, and warm-cache flags are sourced
from `NODE_TIER`, `NODE_MODELS`, `NODE_BACKENDS`, and `NODE_WARM_CACHE`
(all optional). The helpers in `pkg/workerutil` handle the recurring
heartbeats and hardware updates:

``` go
nrClient := pb.NewNodeRegistryClient(conn)
name := os.Getenv("WORKER_NAME")
if name == "" {
  name = "worker_small"
}
registerNode(ctx, nrClient, simpleworker.Options{
    Name:      name,
    Tier:      "small",
    Models:    []string{"tinyllama"},
    Backends:  []string{"llama"},
    WarmCache: true,
})
nrClient.UpdateHardwareInfo(ctx, &pb.UpdateHardwareInfoRequest{
  Name: name,
  Info: workerutil.CollectHardwareInfo(),
})
hb := workerutil.EnvDuration("HEARTBEAT_INTERVAL_SEC", 30*time.Second)
hw := workerutil.EnvDuration("HW_UPDATE_INTERVAL_SEC", 5*time.Minute)
workerutil.StartHardwareUpdate(ctx, nrClient, name, hw)
workerutil.StartHeartbeat(ctx, nrClient, name, hb)
```

The helpers detect the IP and MAC automatically and send a `Heartbeat`
every 30 seconds by default. Set `NODE_IP` to override the detected
address. Adjust the interval with `HEARTBEAT_INTERVAL_SEC`. Hardware
information is updated once immediately and then every five minutes by
default. Override the period with `HW_UPDATE_INTERVAL_SEC`. Set
`HW_INIT_UPDATE=1` if the early update is unnecessary.

Backends are canonicalised (`llama`, `bitnet`, `onnx`, `llama-server`,
`vllm`, `tensorrt`) before they are persisted. When workers do not
advertise backends the orchestrator falls back to its default (`llama`).
As soon as a worker with `backends: [bitnet]` is online the scheduler
can route eco-mode jobs to it without waiting for manual configuration.

Stability details: - Registration: the worker retries `RegisterNode`
with an exponential backoff (base 500 ms, max 30 s) until it succeeds or
the process shuts down. - gRPC keepalive is enabled on both server and
clients; reconnect backoff (base 500 ms, max 5 s) is set on the worker
dialer. During local development each worker must use a unique `NODE_IP`
such as `127.0.0.2` or `127.0.0.3`. Add the same values to
`infra/nodes.yaml` so the orchestrator resolves the correct address when
workers register themselves.

Planned additions include a sync step for Buildx so new nodes
automatically receive the correct container images.

# ## Inspiration from other projects

-   **Kubernetes** uses a lease and heartbeat mechanism in the kubelet.
    See
    [kubelet.go](https://github.com/kubernetes/kubernetes/blob/master/pkg/kubelet/kubelet.go#L1010-L1030).
-   **Nomad** registers and heartbeats via a dedicated goroutine. See
    [client.go](https://github.com/hashicorp/nomad/blob/main/client/client.go#L1790-L1870).
-   **Buildkite agent** relies on periodic pings to stay connected;
    optional GPU checks use `nvidia-smi`.
-   **Consul** marks services healthy through TTL checks that must be
    renewed regularly.

These projects separate detection helpers from the main logic and run
the heartbeat loop with context cancellation for safe shutdowns.

# # Data exchange overview

Workers share their **name**, **IP** and **MAC address** via
`RegisterNode` and keep the entry alive with regular `Heartbeat` calls
on port `9000`. With the Redis backend, entries live under
`node:<name>`/`node:<name>:hb` keys; with the file backend the
orchestrator mirrors the data into `infra/nodes.yaml` and reloads
changes through an `fsnotify` watcher. The Buildx helper still reads the
YAML file when present to attach each node to the builder over TCP port
`2375`. Container images are pushed to the local registry on port `5000`
so all workers pull the same versions.

``` text
worker ── RegisterNode/Heartbeat ──▶ orchestrator
                               │
                               └─ writes infra/nodes.yaml
build host ── read nodes.yaml ─▶ buildx attach over 2375 ─▶ worker
build host ── push images 5000 ─▶ registry ── pull ─▶ worker
```

# ## Architecture

``` mermaid
flowchart LR
    W(Worker) -- "gRPC 9000" --> O(Orchestrator)
    O -- write --> F[nodes.yaml]
    B(Build host) -- read --> F
    B -- "push 5000" --> R(Registry)
    R -- "pull 5000" --> W
```

# ## Hardware update flow

``` mermaid
flowchart LR
    W(Worker) -- UpdateHardwareInfo --> O(Orchestrator)
    O -- write --> H[hardware.yaml]
    B(Build host) -- read --> H
```

For more how-to documents covering development, build and operations
tasks, see the [README](README.md) in this folder.

# # Takeaway

Keeping a central registry ensures each node stays visible and ready for
new tasks.
