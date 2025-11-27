# Guides Overview

*A nimble hummingbird points to the right perch first.*

**Note: Ongoing consolidation - outdated guides regularly archived to
`docs/archive/outdated_guides/`**

This section collects all how-to documents. Start with the
**Quickstart** if you just want a running stack. Run
`fluxibri model env`, then `fluxibri build`, and finally `fluxibri up`
to launch the services. The command chain verifies tools via
`fluxibri check --strict` and prints each step when you add `-v`. The
script `scripts/build_everything.sh` remains available for special
cases. The main README now details the workflow in the **First time
setup**, **Rebuild after code changes** and **Start without rebuilding**
sections. Run `fluxibri up` on subsequent runs to reuse the images.

Key beginner documents:

-   [CLI Quickstart](CLI_Quickstart.md)
-   [Fluxibri Manifesto](../../general/Fluxibri_Manifesto.md)
-   [Distributed Cluster Quickstart](Distributed_Cluster_Quickstart.md)
-   [Dev Up Workflow](Dev_Up_Workflow.md)
-   [Fluxi Build Workflow](Fluxi_Build_Workflow.md)
-   [Environment Variables](Environment.md)
-   [Setup Options](../../how-to/quickstart/COMPLETE_SETUP_GUIDE.md#-phase-2-clone--environment-5-min)
-   [Rootless Containers](Rootless_Containers.md)
-   [API Server](API_Server.md)
-   [Precommit Hooks](Precommit_Hooks.md)
-   [Check Prerequisites](Check_Prerequisites.md)
-   [Script Prerequisites](Script_Prerequisites.md)
-   [Toolchain Install Commands](Toolchain_Install.md)
-   [Worker Batcher Prototype](Worker_Batcher.md)
-   [KV Cache Optimizations](KV_Cache_Optimizations.md)
-   [Memory Requirements](Memory_Requirements.md)
-   [Warp-Core Integration Guide](Warp_Core_Integration_Guide.md)
-   [Model Candidate Shortlist](Model_Candidate_Shortlist.md)
-   [Cline Integration Guide](Cline_Integration_Guide.md)
-   [API Documentation](../reference/API_Documentation.md) --- complete
    API reference for gRPC services and REST endpoints
-   [Configuration System](Configuration_System.md) --- comprehensive
    guide to Fluxibri's enhanced configuration system with type safety
    and validation

-Handy CLI commands:

-   `./fluxibri install --yes` -- install prerequisites
-   `scripts/checks/check_prereqs.sh` -- validate `llama.cpp` and Redis
    Stack
-   `./fluxibri logs [--plain]` -- follow service output (TUI by
    default, stdout with `--plain`)
-   `./fluxibri cleanup --prune-volumes` -- remove containers and cached
    layers

Guides are grouped into three main categories:

-   **Development** -- local setup, CLI usage and everyday commands.
-   **Build** -- compiling binaries and container images for multiple
    platforms.
    - [Xgo Cross Compile](Xgo_Cross_Compile.md)
    - [Multi-Arch Build](Multi_Arch_Build.md)
-   **Operations** -- ongoing maintenance like logging, backups,
    repository cleanup and hardware notes.
    - [Operations](Operations.md)
    - [Local PV and Battery Wiring](PV_Battery_Wiring.md)
    - [Conky Resource Monitor](Conky_Resource_Monitor.md)
    - [WiFi and NFS Monitoring](WiFi_NFS_Monitoring.md)
    - [Network Optimizations](Network_Optimizations.md)
    - [Git Cleanup](Git_Cleanup.md)
    - [Stack Stability Guide](Stack_Stability.md)
    - [Systemd Services](Systemd_Services.md)

# ## Model Lookup Flow

*Our bird checks its cache before searching far afield.*

Fluxibri follows these steps whenever weights are required:

1.  Reuse existing files under `${MODEL_CACHE}`.
2.  When `MODEL_CACHE_SERVER` is defined the startup script mounts it
    via
    [`scripts/mount_model_cache.sh`](../../../scripts/mount_model_cache.sh).
3.  The CLI downloads the weights only when the paths remain missing.

This approach keeps network traffic low and speeds up startup on every
node.

Style conventions and reference guidelines round things off. See
[Reference Style](Reference_Style.md) for citation details and [Writing
Style Guide](Writing_Style_Guide.md) for the Kolibri-Fluxkompensator
tone. Each page has a short summary in its header so you can skim the
sidebar or search results. For a list of canonical guides and moved
pages, see the [Consolidation Map](Consolidation_Map.md).

See the [Retriever guide](Retriever.md) for details on the service that
provides context to the orchestrator. For an overview of the Cobra-based
CLI, see [Cobra CLI Overview](Cobra_CLI_Overview.md). Details on the
command directories and Redis usage live in [Cobra Redis
Overview](Cobra_Redis_Overview.md).

For benchmarking retrieval quality, run the [Ragnar`\u0`{=tex}0f6k
Benchmark](Ragnarok_Benchmark.md). To measure worker throughput, see
[Benchmarking](Benchmarking.md).

Takeaway: Follow these guides in order---quickstart, environment, build,
then ops---and you'll be hovering steadily in minutes.

Research pointers - Open technical & mathematical questions:
`../concepts/Open_Technical_Questions_2025.md`
