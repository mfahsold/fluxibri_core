---
title: "TUI Stack Management"
updated: 2026-01-09
---

# TUI Stack Management

The Fluxibri TUI provides integrated stack management, allowing you to
start, stop, monitor, and troubleshoot services without leaving the
interface.

# # User Journey

# ## First-Time Setup

``` bash
# 1. Clone the repository
git clone https://github.com/mfahsold/fluxibri_core.git
cd fluxibri_core

# 2. Run quickstart (installs prerequisites, builds everything)
./scripts/quickstart.sh

# 3. Launch TUI
./fluxibri up
```

**What quickstart does:** - ✅ Detects OS (Ubuntu/Debian, Fedora/RHEL,
macOS) - ✅ Installs system packages (build-essential, cmake, ffmpeg,
redis, etc.) - ✅ Detects GPU (NVIDIA, AMD, Intel, Adreno, Apple, ARM
Mali) - ✅ Runs GPU-specific setup scripts - ✅ Builds llama.cpp with
optimal flags for your architecture - ✅ Builds Go binaries (fluxibri
CLI, workers, services) - ✅ Validates Hugging Face token - ✅ Downloads
required models - ✅ Runs quick tests to validate build - ✅ Creates
`.env.local` with normalized paths

# ## Subsequent Runs

``` bash
# Just launch the TUI
./fluxibri up

# Or with preflight check
./fluxibri up --preflight

# Non-interactive stack start
./fluxibri up --non-interactive
```

# ## Experimental features

`fluxibri up` starts with several roadmap features gated by environment
variables. When they are disabled the TUI shows a reminder banner.
Enable them explicitly when you are ready to test:

-   **Latent Reasoner** -- `LATENT_REASONER_ENABLED=1` (see [Latent
    Space Computing](../concepts/Latent_Space_Computing.md)).
-   **Energy auctions** -- `SCHEDULER_STRATEGY=auction` (refer to the
    energy roadmap in
    [Product_Requirements_Document.md](../../Product_Requirements_Document.md)).
-   **NVML energy telemetry** -- `MEMVID_ENERGY_MONITOR=1` with
    `MEMVID_ENERGY_SOURCE=nvml` (details in
    [Warp_Core_Energy_Integration.md](../concepts/Warp_Core_Energy_Integration.md)).

Leave these unset for stable demo flows; toggle them on when you want to
exercise the experimental paths.

# # TUI Main Menu

    ╭─────────────────────────────────────────────────────────────────╮
    │                    Fluxibri — Main Menu                          │
    ├─────────────────────────────────────────────────────────────────┤
    │                                                                   │
    │  [Stack] 1/S  Start AI Stack                                     │
    │               Start core services, workers, and API bridge       │
    │                                                                   │
    │  [Stack] 2/D  Stop AI Stack                                      │
    │               Gracefully stop all running services               │
    │                                                                   │
    │  [Stack] 3/R  Restart Stack                                      │
    │               Stop and restart with fresh configuration          │
    │                                                                   │
    │  [Monitor] 4/M  Health Dashboard                                 │
    │               Real-time metrics, GPU usage, service status       │
    │                                                                   │
    │  [Monitor] 5/L  View Logs                                        │
    │               Browse and search service logs                     │
    │                                                                   │
    │  [Settings] 6/C  Configure                                       │
    │               Edit and validate .env configuration               │
    │                                                                   │
    │  [Exit] 0/X  Exit                                                │
    │               Leave the hummingbird's nest                       │
    │                                                                   │
    ├─────────────────────────────────────────────────────────────────┤
    │  ↑/↓: navigate   Enter: select   /: filter   Q: back            │
    ╰─────────────────────────────────────────────────────────────────╯

# # Stack Control

# ## Start Stack (1/S)

Shows a wizard to configure and launch the stack:

    ╭─────────────────────────────────────────────────────────────────╮
    │                         Start AI Stack                           │
    ├─────────────────────────────────────────────────────────────────┤
    │                                                                   │
    │  Select deployment mode:                                         │
    │                                                                   │
    │  ● Single Node (All-in-one)                                      │
    │    Run everything on this machine                                │
    │                                                                   │
    │  ○ Controller Node                                               │
    │    Orchestrator + API, workers connect from other machines       │
    │                                                                   │
    │  ○ Worker Node                                                   │
    │    Connect to a remote controller                                │
    │                                                                   │
    │  ○ Docker Compose                                                │
    │    Use docker-compose.yml stack (recommended for dev)            │
    │                                                                   │
    │  Select profiles (Docker Compose mode):                          │
    │  [✓] Core services (orchestrator, retriever, workers)            │
    │  [✓] Monitoring (Prometheus + Grafana)                           │
    │  [ ] Logging (Loki + Promtail)                                   │
    │  [ ] Registry (Local container registry)                         │
    │                                                                   │
    │  [Start] [Cancel]                                                │
    │                                                                   │
    ╰─────────────────────────────────────────────────────────────────╯

**Docker Compose mode execution:**

``` bash
# Internally runs:
docker compose -f deploy/compose/docker-compose.yml \
  --profile controller \
  --profile monitoring \
  up -d
```

**Progress display:**

    Starting AI Stack...

    ✓ Redis               [STARTED]  :6379
    ✓ Orchestrator        [STARTED]  :50051
    ✓ Retriever           [STARTED]  :50052
    ✓ Worker (Small)      [STARTING] :50053
    ✓ API Server          [STARTED]  :8100
    ✓ Prometheus          [STARTED]  :9090
    ✓ Grafana             [STARTED]  :3000

    Stack started successfully! Press any key to return to menu.

# ## Stop Stack (2/D)

    ╭─────────────────────────────────────────────────────────────────╮
    │                          Stop AI Stack                           │
    ├─────────────────────────────────────────────────────────────────┤
    │                                                                   │
    │  Stopping services gracefully...                                 │
    │                                                                   │
    │  ✓ API Server          [STOPPED]                                 │
    │  ✓ Worker (Small)      [STOPPED]                                 │
    │  ✓ Retriever           [STOPPED]                                 │
    │  ✓ Orchestrator        [STOPPED]                                 │
    │  ✓ Grafana             [STOPPED]                                 │
    │  ✓ Prometheus          [STOPPED]                                 │
    │  ✓ Redis               [STOPPED]                                 │
    │                                                                   │
    │  All services stopped. Press any key to return.                  │
    │                                                                   │
    ╰─────────────────────────────────────────────────────────────────╯

# ## Restart Stack (3/R)

Combines stop + start with progress indicator:

    Restarting AI Stack...

    [1/2] Stopping services...   ████████████████████ 100%
    [2/2] Starting services...   ████████████░░░░░░░░  60%

    Current: Starting Worker (Small)...

# # Health Dashboard (4/M)

Real-time monitoring with auto-refresh every 2 seconds:

    ╭─────────────────────────────────────────────────────────────────╮
    │                        Health Dashboard                          │
    │                                                                   │
    │  Auto-refresh: 2s   Last update: 14:23:45   [R]efresh [Q]uit    │
    ├─────────────────────────────────────────────────────────────────┤
    │                                                                   │
    │  Services                                      Status   Uptime   │
    │  ━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━   │
    │  orchestrator:50051                            ●  UP    2h 34m   │
    │  retriever:50052                               ●  UP    2h 34m   │
    │  worker_small:50053                            ●  UP    2h 33m   │
    │  api_server:8100                               ●  UP    2h 34m   │
    │  redis:6379                                    ●  UP    2h 34m   │
    │  prometheus:9090                               ●  UP    2h 34m   │
    │  grafana:3000                                  ●  UP    2h 34m   │
    │                                                                   │
    │  System Resources                                                │
    │  ━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━   │
    │  CPU:  [████████████░░░░░░░░] 62%   12 cores @ 3.2 GHz          │
    │  RAM:  [████████░░░░░░░░░░░░] 42%   6.8 GB / 16 GB              │
    │  Disk: [███░░░░░░░░░░░░░░░░░] 15%   28 GB / 200 GB              │
    │                                                                   │
    │  GPU: Qualcomm Adreno 740                                        │
    │  ━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━   │
    │  Utilization: [████████████░░░░░░░░] 58%                         │
    │  Memory:      [██████░░░░░░░░░░░░░░] 32%   2.5 GB / 8 GB        │
    │  Temperature: 64°C                                                │
    │                                                                   │
    │  Request Metrics (last 1 hour)                                   │
    │  ━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━   │
    │  Total Requests:     1,234                                       │
    │  Avg Response Time:  245ms                                       │
    │  Error Rate:         0.2%                                        │
    │  Tokens Generated:   456,789                                     │
    │                                                                   │
    ╰─────────────────────────────────────────────────────────────────╯

**Data sources:** - Service status: `docker compose ps` or gRPC health
checks - System resources: `/proc/stat`, `/proc/meminfo`, `df` - GPU
metrics: `nvidia-smi`, `rocm-smi`, `adreno-gpu-top`, etc. - Request
metrics: Prometheus queries or Redis stats

# # Log Viewer (5/L)

Interactive log browser with filtering and search:

    ╭─────────────────────────────────────────────────────────────────╮
    │                          Service Logs                            │
    │                                                                   │
    │  Service: [orchestrator ▼]   Filter: [____________________]     │
    │  Auto-scroll: [✓]   Level: [ALL ▼]   [Clear] [Export]           │
    ├─────────────────────────────────────────────────────────────────┤
    │                                                                   │
    │  14:23:42 INFO  [orchestrator] Received job request              │
    │                  job_id=req-abc123 model=mistral                 │
    │  14:23:42 DEBUG [orchestrator] Routing to worker pool=small      │
    │  14:23:43 INFO  [orchestrator] Job dispatched worker=worker-1    │
    │  14:23:45 INFO  [orchestrator] Streaming response chunks=42      │
    │  14:23:47 INFO  [orchestrator] Job completed tokens=156          │
    │                  duration=4.2s                                   │
    │  14:24:01 WARN  [orchestrator] Worker pool saturation            │
    │                  active=5/5 queued=3                             │
    │  14:24:15 INFO  [orchestrator] Worker registered                 │
    │                  worker_id=worker-2 addr=10.0.0.12:50053         │
    │                                                                   │
    │  ─ End of logs ─                                                 │
    │                                                                   │
    ├─────────────────────────────────────────────────────────────────┤
    │  ↑/↓: scroll   /: search   S: toggle auto-scroll   Q: back      │
    ╰─────────────────────────────────────────────────────────────────╯

**Service selector:** - `orchestrator` - Job routing and coordination -
`retriever` - Context retrieval (Warp/Redis) - `worker_small` - Small
model inference - `worker_micro` - Micro model inference -
`worker_voice` - Voice processing - `api_server` - OpenAI-compatible
API - `redis` - Redis logs - `all` - All services combined

**Log sources:** - Docker Compose mode:
`docker compose logs -f <service>` - Bare-metal mode:
`tail -f logs/<service>.log`

**Features:** - Real-time tail with auto-scroll - Filter by log level
(DEBUG/INFO/WARN/ERROR) - Text search with highlight - Export logs to
file - Jump to timestamp

# # Configuration Editor (6/C)

Interactive `.env` editor with validation:

    ╭─────────────────────────────────────────────────────────────────╮
    │                      Configuration Editor                        │
    │                                                                   │
    │  File: .env   [Save] [Reload] [Validate] [Cancel]               │
    ├─────────────────────────────────────────────────────────────────┤
    │                                                                   │
    │  # Core Configuration                                            │
    │  MODEL_CACHE=/home/user/fluxibri-models                          │
    │  HF_TOKEN=hf_xxxxxxxxxxxxxxxxxxxxxxxxxx                          │
    │                                                                   │
    │  # Retrieval                                                     │
    │  CTX_STORE=warp                          ✓ Valid                 │
    │  RERANK_ENABLE=1                         ✓ Valid                 │
    │  RERANK_PROVIDER=llama-server            ✓ Valid                 │
    │                                                                   │
    │  # Web Research                                                  │
    │  WEB_RESEARCH_ENABLED=1                  ✓ Valid                 │
    │  WEB_RESEARCH_DEFAULT_TIER=balanced      ✓ Valid                 │
    │  BRAVE_API_KEY=                          ⚠ Missing (optional)    │
    │                                                                   │
    │  # Performance                                                   │
    │  ENABLE_KV_CACHE=1                       ✓ Valid                 │
    │  ENABLE_BACKCHANNEL=true                 ✓ Valid                 │
    │  ENABLE_PPROF=true                       ✓ Valid                 │
    │                                                                   │
    │  # Logging                                                       │
    │  LOG_LEVEL=DEBUG                         ✓ Valid                 │
    │                                                                   │
    │  ─ End of file ─                                                 │
    │                                                                   │
    ├─────────────────────────────────────────────────────────────────┤
    │  ↑/↓: scroll   E: edit line   S: save   V: validate   Q: back   │
    ╰─────────────────────────────────────────────────────────────────╯

**Validation checks:** - ✓ Path existence (MODEL_CACHE, CTX_DOC_DIR) - ✓
Enum values (CTX_STORE, RERANK_PROVIDER, LOG_LEVEL) - ✓ Token format
(HF_TOKEN starts with `hf_`) - ⚠ Optional warnings (missing API keys) -
✗ Errors block saving

# # Command-Line Integration

All TUI features are accessible via CLI:

``` bash
# Start stack non-interactively
./fluxibri stack start --mode compose --profile monitoring

# Stop stack
./fluxibri stack stop

# Restart stack
./fluxibri stack restart

# Check health
./fluxibri stack health

# View logs
./fluxibri stack logs --service orchestrator --tail 100

# Validate config
./fluxibri config validate

# Edit config (opens $EDITOR)
./fluxibri config edit
```

# # Architecture

# ## Stack Control Backend

``` go
// pkg/stack/controller.go
package stack

type Controller struct {
    mode StackMode // Compose, BareMetal, Kubernetes
}

type StackMode int
const (
    ModeCompose StackMode = iota
    ModeBareMetal
    ModeKubernetes
)

func (c *Controller) Start(opts StartOptions) error {
    switch c.mode {
    case ModeCompose:
        return c.startCompose(opts)
    case ModeBareMetal:
        return c.startBareMetal(opts)
    case ModeKubernetes:
        return c.startKubernetes(opts)
    }
}

func (c *Controller) startCompose(opts StartOptions) error {
    args := []string{"compose", "-f", "deploy/compose/docker-compose.yml"}
    for _, profile := range opts.Profiles {
        args = append(args, "--profile", profile)
    }
    args = append(args, "up", "-d")
    return exec.Command("docker", args...).Run()
}

func (c *Controller) Status() (*StackStatus, error) {
    // Query docker compose ps or gRPC health checks
}

func (c *Controller) Stop() error {
    // Graceful shutdown
}
```

# ## TUI Components

``` go
// cmd/fluxibri/tui_stack_control.go
package main

import tea "github.com/charmbracelet/bubbletea"

type stackControlModel struct {
    controller *stack.Controller
    status     *stack.StackStatus
    err        error
}

func (m stackControlModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
    switch msg := msg.(type) {
    case stackStatusMsg:
        m.status = msg.status
        return m, pollStackStatus
    case tea.KeyMsg:
        switch msg.String() {
        case "s":
            return m, startStack
        case "d":
            return m, stopStack
        case "r":
            return m, restartStack
        }
    }
    return m, nil
}
```

# # Docker Compose Integration

The stack uses profiles for flexible deployment:

``` yaml
# deploy/compose/docker-compose.yml
services:
  orchestrator:
    profiles: [controller, single]
# ...

  worker_small:
    profiles: [workers, single]
# ...

  prometheus:
    profiles: [monitoring]
# ...

  loki:
    profiles: [logging]
# ...
```

**Profile combinations:** - `single`: All-in-one (controller +
workers) - `controller`: Orchestrator + API only - `workers`: Workers
only (connect to remote controller) - `monitoring`: Prometheus +
Grafana - `logging`: Loki + Promtail - `registry`: Local container
registry

# # Prerequisites Summary

**Automated by quickstart.sh:**

  Component     Ubuntu/Debian          Fedora/RHEL          macOS
  ------------- ---------------------- -------------------- -------------
  Build tools   build-essential        gcc-c++              Xcode CLI
  CMake         cmake                  cmake                cmake
  pkg-config    pkg-config             pkgconf-pkg-config   pkg-config
  FFmpeg        ffmpeg                 ffmpeg               ffmpeg
  libcurl       libcurl4-openssl-dev   libcurl-devel        curl
  Git + LFS     git git-lfs            git git-lfs          git git-lfs
  Redis         redis-stack-server     redis                redis
  ccache        ccache                 ccache               ccache

**GPU-specific (auto-detected):** - NVIDIA: CUDA Toolkit + cuDNN - AMD:
ROCm + MIOpen - Intel: oneAPI + oneDNN - Qualcomm Adreno: Vulkan SDK +
Adreno drivers - Apple: Metal (built-in on macOS) - ARM Mali: Mali SDK +
OpenCL

# # Troubleshooting

# ## Stack won't start

**Check Docker Compose status:**

``` bash
docker compose -f deploy/compose/docker-compose.yml ps
docker compose -f deploy/compose/docker-compose.yml logs
```

**Common issues:** - Port already in use (check with `netstat -tuln`) -
Missing models (run `./fluxibri install models`) - Invalid `.env` config
(run `./fluxibri config validate`)

# ## Services crash on ARM

**LTO issues:**

``` bash
# Disable LTO in .env
export LLAMA_LTO=0

# Rebuild
./scripts/quickstart/build.sh --force
```

# ## GPU not detected

``` bash
# Run detection manually
./scripts/detect_gpu.sh

# Check setup scripts
ls -la scripts/setup_*_*.sh

# Run vendor-specific setup
./scripts/setup_nvidia_cuda.sh  # or amd_rocm, intel_oneapi, etc.
```

# # Related Documentation

-   [Quickstart Guide](../../1_tutorials/quickstart_tldr.md) - Initial setup
-   [Docker Compose Migration](Docker_Compose_Migration.md) - Profile
    system
-   [GPU Auto-Detection](GPU_Auto_Detection.md) - Hardware detection
-   [Dev Testing & Benchmarking](Dev_Testing_Benchmarking.md) -
    Performance validation
-   [Common Commands](CommonCommands.md) - CLI reference

# # Dashboard Overview

The current Dev Up dashboard splits the screen into three regions:

-   **Chat panel** (left): streams `fluxibri ask` responses and accepts
    new prompts via the input line (`Enter` to send).
-   **Context navigator** (right): lists retrieved documents and lets
    you inspect their metadata/snippets.
-   **System metrics** (bottom): shows Warp-Core artefact paths, GPU
    detection results, and the last query latency/token count. Use
    `Ctrl+R` to refresh.

Quick keys: `Ctrl+S` start `dev-up`, `Ctrl+X` stop it, `Ctrl+R` refresh
metrics, `Ctrl+C` exit the dashboard.

# # Summary

The TUI provides a unified interface for: - ✅ **One-command setup**:
`quickstart.sh` installs everything - ✅ **Visual stack control**:
Start/stop/restart with progress bars - ✅ **Real-time monitoring**:
Health dashboard with GPU metrics - ✅ **Log aggregation**:
Multi-service log viewer with search - ✅ **Config validation**:
Interactive editor with checks - ✅ **Cross-platform**: Works on
Ubuntu/Debian, Fedora/RHEL, macOS - ✅ **Multi-architecture**: ARM64 and
AMD64 with optimal builds

Use `./fluxibri up` to manage your entire stack from a single TUI!
