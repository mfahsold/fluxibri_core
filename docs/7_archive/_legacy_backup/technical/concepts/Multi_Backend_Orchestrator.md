# Multi-Backend Orchestrator: Design & Implementation Plan

**Status:** Proposed \| **Owner:** KI-Copilot \| **Updated:** 2025-10-08

# # 1. Executive Summary

This document outlines a strategic architectural enhancement to the
Fluxibri ecosystem: the **Multi-Backend Orchestrator**. The goal is to
evolve our current single-backend (llama.cpp) system into a dynamic,
flexible, and resource-aware platform capable of leveraging a diverse
array of inference backends (vLLM, SGLang, PowerInfer, etc.). This will
enable us to route inference jobs based on model requirements, hardware
availability, and performance targets, optimizing for speed, cost, and
energy consumption.

# # 2. Problem Statement

The current architecture is tightly coupled to a single `llama.cpp`
backend. This monolithic design presents several limitations: - **Lack
of Flexibility:** We cannot easily integrate or experiment with new,
potentially more performant or efficient inference engines. -
**Suboptimal Resource Utilization:** We cannot route small, simple
requests to lightweight models or CPU-only backends, nor can we direct
large, complex jobs to high-performance GPU backends. - **Scalability
Bottlenecks:** Scaling is "all or nothing." We cannot scale specific
backends independently based on demand. - **Resilience:** A failure in
the single backend can bring down the entire inference capability of the
system.

# # 3. Proposed Architecture

We will introduce a new service/module, the **BackendSelector**, and a
configuration-driven **Backend Registry**.

# ## 3.1. Core Components

1.  **Backend Registry (`backends.yaml`):**
    - A central YAML configuration file that defines all available
        inference backends.
    - Each entry will specify the backend's `name`, `type` (e.g.,
        `llama.cpp`, `vllm`, `sg-lang`), `endpoint`, supported
        `architectures` (e.g., `gemma`, `llama3`), required `hardware`
        (`cpu`, `gpu`), and other metadata like `energy_profile` (`low`,
        `high`).
    - This registry will be loaded at startup by the Orchestrator.
2.  **BackendSelector Service (`pkg/backendselector`):**
    - A new Go package responsible for the core routing logic.
    - It will expose a function:
        `SelectBackend(job *Job) (*Backend, error)`.
    - The initial implementation will use a simple strategy (e.g., "if
        job needs GPU, find a GPU backend").
    - Future iterations will incorporate more sophisticated logic
        based on model size, job complexity, and real-time backend load.
3.  **Orchestrator Integration:**
    - The main Orchestrator service will load the `backends.yaml`
        registry on startup.
    - When a new inference job is created, the Orchestrator will call
        the `BackendSelector`.
    - The selected backend's information (e.g., its specific Redis job
        queue) will be attached to the job metadata.
4.  **Adapter Pattern for Backends:**
    - To standardize communication, we will use the Adapter pattern.
    - Each backend type will have a corresponding gRPC "adapter" or
        "worker" that translates the standard job format into the
        backend's specific API calls.
    - For example, a `vLLMWorker` will receive a job and make a
        request to the vLLM's OpenAI-compatible API endpoint.
5.  **Job Routing via Redis:**
    - Instead of a single job queue, we will use multiple,
        backend-specific Redis queues (e.g., `jobs:llama_cpp`,
        `jobs:vllm`).
    - The Orchestrator will push the job to the queue corresponding to
        the backend selected by the `BackendSelector`.
    - Each worker/adapter will listen only to its designated queue.

# ## 3.2. Data Flow Diagram

``` mermaid
graph TD
    subgraph "User Interaction"
        A[API Server] -- gRPC --> B[Orchestrator]
    end

    subgraph "Orchestration & Routing"
        B -- 1. Create Job --> B
        B -- 2. Call SelectBackend(job) --> C{BackendSelector}
        C -- 3. Consults Registry --> D[(Backend Registry)]
        C -- 4. Returns Selected Backend --> B
        B -- 5. Enqueues Job in Backend-specific Queue --> E[Redis]
    end

    subgraph "Backend-Specific Queues (Redis)"
        E -- "jobs:llama_cpp" --> F[LlamaCPP Worker]
        E -- "jobs:vllm" --> G[vLLM Worker]
        E -- "jobs:sglang" --> H[SGLang Worker]
    end

    subgraph "Inference Backends"
        F -- HTTP --> I[llama.cpp Server]
        G -- OpenAI API --> J[vLLM Container]
        H -- Custom API --> K[SGLang Engine]
    end

    style B fill:#f9f,stroke:#333,stroke-width:2px
    style C fill:#ccf,stroke:#333,stroke-width:2px
```

# # 4. Implementation Plan (Phased Approach)

# ## Phase 0: Foundation & Refactoring (Current Task)

1.  **Create Documentation:** Establish this document as the single
    source of truth.
2.  **Define Backend Data Model:** Create the initial
    `configs/backends.yaml`. Start with a single entry for the existing
    `llama.cpp` backend.
3.  **Implement Backend Registry:** Update the Orchestrator to load and
    parse `backends.yaml` into Go structs.
4.  **Implement Placeholder Selector:** Create the `pkg/backendselector`
    with a simple `SelectBackend` function that, for now, always returns
    the `llama.cpp` backend.
5.  **Integrate Selector:** Wire the `BackendSelector` into the
    Orchestrator's job creation logic.
6.  **Adapt Job Routing:** Modify the job dispatch logic to use the
    backend-specific queue name from the registry (e.g.,
    `jobs:llama_cpp`).

# ## Phase 1: Integrating the First New Backend (vLLM)

1.  **Add vLLM to Registry:** Add a new entry for `vLLM` in
    `backends.yaml`, specifying its hardware requirements (`gpu`) and a
    new queue (`jobs:vllm`).
2.  **Create vLLM Docker Service:** Add a new service to the
    `docker-compose.yml` for deploying a vLLM container. It will be
    configured to expose an OpenAI-compatible API.
3.  **Develop vLLM Adapter:** Create a new `cmd/worker_vllm` service.
    This worker will listen on the `jobs:vllm` queue and is responsible
    for translating the job into an API request to the vLLM service.
4.  **Update Selector Logic:** Enhance the `BackendSelector` with a
    basic rule: if a job requests a model that only vLLM supports,
    select the vLLM backend.

# ## Phase 2: Advanced Routing & Scalability

1.  **Dynamic Load Balancing:** Introduce logic to the `BackendSelector`
    to consider backend load (e.g., queue length in Redis) when making
    routing decisions.
2.  **Model-to-Backend Mapping:** Implement a more robust mapping of
    which models can be served by which backends.
3.  **Health Checks:** The Orchestrator will periodically perform health
    checks on backend endpoints and temporarily remove unhealthy
    backends from the available pool.

# # 5. Configuration Example (`configs/backends.yaml`)

``` yaml
backends:
  - name: "llama_cpp_cpu"
    type: "llama.cpp"
    endpoint: "http://llama_server:8080"
    job_queue: "jobs:llama_cpp"
    hardware: "cpu"
    energy_profile: "low"
    supported_architectures:
      - "mistral"
      - "llama3"
    models:
      - "mistral-7b-instruct-v0.2.Q4_K_M.gguf"

  - name: "vllm_gpu_fast"
    type: "vllm"
    endpoint: "http://vllm_server:8000/v1"
    job_queue: "jobs:vlll"
    hardware: "gpu"
    energy_profile: "high"
    supported_architectures:
      - "gemma"
      - "llama3"
    models:
      - "meta-llama/Llama-3-8B-Instruct"
```
