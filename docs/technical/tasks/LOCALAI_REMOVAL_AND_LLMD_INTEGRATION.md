# LocalAI Removal & llm-d Integration Task Plan

**Project**: Fluxibri Architecture Cleanup & llm-d Migration **Date**:
2025-10-27 **Status**: IN PROGRESS

------------------------------------------------------------------------

# # 🎯 **Executive Summary**

# ## **Problem Statement**

Current Fluxibri architecture has redundant backend layers: -
**LocalAI**: HTTP backend for Whisper STT + Mistral 7B (Phase 1
stopgap) - **Ollama**: HTTP backend for TinyLlama models (micro/small
tiers) - **llm-d**: Kubernetes-native distributed inference (Phase 2
target)

**Findings**: 1. LocalAI is **100% unused** in Go codebase (only
docker-compose references) 2. Whisper uses **standalone binary**
(`WHISPER_BIN`, `WHISPER_MODEL_PATH`), not LocalAI 3. llm-d can handle
all LLM inference (Mistral 7B, TinyLlama) via vLLM/Ollama InferencePools
4. OpenWebUI → Fluxibri → llm-d is the **canonical production
architecture**

# ## **Solution**

**Phase 1 (Junior Task)**: Remove LocalAI service from docker-compose
**Phase 2 (Senior Task)**: Create llm-d InferencePool Helm templates
**Phase 3 (Mid Task)**: Research Whisper integration with llm-d

------------------------------------------------------------------------

# # 🟢 **TASK 1: Remove LocalAI Service (JUNIOR)**

**Assignee**: Junior Developer **Priority**: HIGH **Estimated Time**:
1-2 hours **Skills**: YAML, Docker Compose, basic shell scripting
**Difficulty**: ⭐⭐☆☆☆

# ## **Objective**

Remove unused LocalAI service from `deploy/compose/docker-compose.yml`
to: 1. Simplify architecture (fewer moving parts) 2. Reduce resource
usage (\~2GB image, 6GB memory limit) 3. Align with
Infrastructure-as-Code principles (llm-d orchestration) 4. Prepare for
Kubernetes migration

# ## **Prerequisites**

-   Git working copy of fluxibri_core
-   Docker Desktop running
-   Basic YAML editing skills
-   Familiarity with grep/find commands

# ## **Step-by-Step Instructions**

# ### **Step 1: Remove LocalAI Service Definition** (20 mins)

**File**: `deploy/compose/docker-compose.yml`

**Lines to remove**: 282-321 (entire `localai` service block)

**How to do it**:

``` bash
# Open file in editor
nano deploy/compose/docker-compose.yml

# Navigate to line 282 (search for "localai:")
# Delete from line 282 to 321 (entire service block including:
# - image: localai/localai:v3.0.0
# - ports, environment, volumes, healthcheck, deploy)

# Save and exit
```

**Verification**:

``` bash
# Should return NO results
grep -n "  localai:" deploy/compose/docker-compose.yml
```

# ### **Step 2: Remove Environment Variable References** (30 mins)

**Locations**: 1. **x-container-env anchor** (lines 38, 40):
`yaml    # REMOVE these lines:    LOCALAI_URL: "http://localai:8080"          # LocalAI OpenAI-compatible API    # ...    LOCALAI_ENDPOINT: "http://localai:8080"     # Legacy alias`

2.  **orchestrator service** (lines 150-151):

    ``` yaml
# REMOVE:
    LOCALAI_URL: "http://localai:8080"
    OLLAMA_URL: "http://ollama:11434"
    ```

3.  **status_api service** (check for LOCALAI_URL references)

**Verification**:

``` bash
# Should return ONLY comments/documentation (not env: sections)
grep -n "LOCALAI_URL\|LOCALAI_ENDPOINT" deploy/compose/docker-compose.yml
```

# ### **Step 3: Update .env.example** (15 mins)

**File**: `.env.example`

**Variables to remove** (search for `LOCALAI_` prefix):

``` bash
# REMOVE ALL of these:
LOCALAI_URL=http://localhost:8080
LOCALAI_ENDPOINT=http://localhost:8080
LOCALAI_HTTP_PORT=8080
LOCALAI_GPU_LAYERS=20
LOCALAI_GPU_MEMORY=0
LOCALAI_THREADS=2
LOCALAI_CONTEXT_SIZE=2048
LOCALAI_MEMORY_LIMIT=6G
LOCALAI_MEMORY_RESERVE=2G
LOCALAI_DEBUG=false
LOCALAI_LOG_LEVEL=info
LOCALAI_IMAGE=localai/localai:v3.0.0
LOCALAI_API_KEY=""
```

**Verification**:

``` bash
# Should return: (empty) or only comments
grep "LOCALAI_" .env.example
```

# ### **Step 4: Validate Changes** (15 mins)

``` bash
# Test 1: YAML syntax validation
docker compose -f deploy/compose/docker-compose.yml config > /dev/null
# Expected output: (no errors)

# Test 2: Find lingering references
grep -ri "localai" deploy/compose/ .env.example
# Expected: Only comments like "# Legacy: LocalAI removed 2025-10-27"

# Test 3: Full stack build
./scripts/quickstart.sh
# Expected: ✓ Build completes successfully
```

# ### **Step 5: Update Documentation** (20 mins)

**Files to update**:

1.  **COMPLETE_SETUP_GUIDE.md**:
    - Line 9: Remove "LocalAI/" from architecture description
    - Line 103: Remove `FLUXIBRI_BACKEND=localai` option
    - Line 309: Remove "LocalAI backend ready" from health checks
    - Lines 895-1031: Update backend examples (remove LocalAI
        references)
2.  **README.md**:
    - Line 12: Remove "LocalAI" from backend list
    - Update architecture diagram to show: Fluxibri → llm-d →
        \[Ollama/vLLM\]
3.  **.github/copilot-instructions.md**:
    - Lines 15-21: Update backend list (remove LocalAI)
    - Lines 30-42: Update data flow diagram

**Template for docs updates**:

``` markdown
<!-- BEFORE -->
Backends: LocalAI (primary), Ollama (secondary)

<!-- AFTER -->
Backends: Ollama (CPU), vLLM (GPU) via llm-d InferencePools
```

# ## **Success Criteria**

-   [ ] `docker compose config` passes without errors
-   [ ] No `LOCALAI_*` env vars in docker-compose.yml or .env.example
-   [ ] Stack builds successfully with `./scripts/quickstart.sh`
-   [ ] Stack runs without LocalAI: `docker compose up` shows only
    ollama/redis/orchestrator/retriever
-   [ ] Documentation updated (3 files minimum)
-   [ ] Git commit created with proper message format

# ## **Git Commit Message Template**

    refactor(infra): Remove unused LocalAI service

    - Remove localai service from docker-compose.yml (lines 282-321)
    - Remove LOCALAI_* environment variables from all services
    - Update .env.example (remove 12 LOCALAI_ variables)
    - Update documentation (COMPLETE_SETUP_GUIDE.md, README.md, copilot-instructions.md)

    Rationale:
    - LocalAI was Phase 1 stopgap during CGO worker deprecation
    - Whisper uses standalone binary (not LocalAI)
    - llm-d InferencePools handle all LLM inference (Phase 2)
    - Reduces resource usage (~2GB image, 6GB memory)

    Migration path: Fluxibri → llm-d → [Ollama/vLLM/SGLang]

    See: docs/technical/tasks/LOCALAI_REMOVAL_AND_LLMD_INTEGRATION.md

# ## **Common Pitfalls & Troubleshooting**

**Issue**: `docker compose config` shows errors about missing variables

``` bash
# Solution: Check for typos in env var names
grep -n "LOCALAI" deploy/compose/docker-compose.yml
# Should return: (empty)
```

**Issue**: Stack fails to start after removal

``` bash
# Solution: Check orchestrator logs for backend connection errors
docker logs fluxibri-orchestrator-1 --tail=50

# Verify FLUXIBRI_BACKEND is set correctly
grep "FLUXIBRI_BACKEND" .env.local
# Should show: FLUXIBRI_BACKEND=ollama (or vllm)
```

**Issue**: Documentation references still mention LocalAI

``` bash
# Find all remaining references
grep -r "LocalAI" docs/ README.md .github/
# Update each file to use "Ollama" or "llm-d" instead
```

# ## **Estimated Timeline**

  Step                        Time         Cumulative
  --------------------------- ------------ ------------
  Remove service definition   20 mins      20 mins
  Remove env vars             30 mins      50 mins
  Update .env.example         15 mins      1h 5m
  Validate changes            15 mins      1h 20m
  Update documentation        20 mins      1h 40m
  **Total**                   **1h 40m**   \-

**Buffer time**: +20 mins for troubleshooting = **\~2 hours total**

------------------------------------------------------------------------

# # 🔴 **TASK 2: Create llm-d InferencePool Helm Templates (SENIOR)**

**Assignee**: Senior Developer (AI Agent) **Priority**: CRITICAL
**Estimated Time**: 6-8 hours **Skills**: Kubernetes CRDs, llm-d
architecture, Helm templates, distributed systems **Difficulty**:
⭐⭐⭐⭐⭐

# ## **Objective**

Create production-ready Helm templates for llm-d InferencePools that: 1.
Replace LocalAI/direct-Ollama backends with Gateway-routed inference 2.
Define 3 InferencePools (micro, small, big tiers) 3. Integrate with
Fluxibri Orchestrator for intelligent routing 4. Support autoscaling
based on load

# ## **Architecture Overview**

**Target State**:

    ┌─────────────┐
    │  OpenWebUI  │ (End-user ChatGPT-like interface)
    └──────┬──────┘
           │ HTTP POST /v1/chat/completions
           ↓
    ┌─────────────────────────┐
    │ Fluxibri API Server     │ (OpenAI-compatible API - port 8100)
    └──────┬──────────────────┘
           │ gRPC GenerateRequest
           ↓
    ┌─────────────────────────┐
    │ Fluxibri Orchestrator   │ (Intelligent routing - port 9000)
    │  - Query complexity     │
    │  - Cascade logic        │
    │  - Energy awareness     │
    └──────┬──────────────────┘
           │ HTTP /v1/chat/completions
           ↓
    ┌─────────────────────────┐
    │    llm-d Stack          │
    │  ┌──────────────────┐   │
    │  │ Inference Gateway│   │ (IGW - K8s Gateway API)
    │  │ (kgateway/Istio) │   │
    │  └────────┬─────────┘   │
    │           │              │
    │  ┌────────▼──────────┐  │
    │  │ InferencePool CRs │  │ (Kubernetes Custom Resources)
    │  ├──────────────────┬┘  │
    │  │ 1. micro tier    │   │ → Ollama (qwen2.5:0.5b)  [CPU - 2 replicas]
    │  │ 2. small tier    │   │ → Ollama (tinyllama)     [CPU - 2 replicas]
    │  │ 3. big tier      │   │ → vLLM (Mistral-7B)      [GPU - 1 replica]
    │  └──────────────────┘   │
    └─────────────────────────┘

# ## **Implementation Plan**

# ### **Phase 1: Research & Design** (2 hours)

1.  **Study llm-d InferencePool CRD** (45 mins):

    - Read `third_party/llm-d/guides/QUICKSTART.md`
    - Analyze example values.yaml from `guides/inference-scheduling/`
    - Understand Gateway API integration

2.  **Design InferencePool specifications** (45 mins):

    ``` yaml
# Micro Tier Spec
    name: fluxibri-inference-micro
    model: Qwen/Qwen3-0.6B (qwen2.5:0.5b)
    backend: Ollama
    replicas: 2
    resources:
      cpu: 2 cores
      memory: 4Gi
    autoscaling:
      min: 1
      max: 4
      targetCPU: 70%

# Small Tier Spec
    name: fluxibri-inference-small
    model: TinyLlama/TinyLlama-1.1B-Chat
    backend: Ollama
    replicas: 2
    resources:
      cpu: 4 cores
      memory: 8Gi
    autoscaling:
      min: 1
      max: 6
      targetCPU: 70%

# Big Tier Spec
    name: fluxibri-inference-big
    model: mistralai/Mistral-7B-Instruct-v0.2
    backend: vLLM
    replicas: 1
    resources:
      nvidia.com/gpu: 1
      memory: 24Gi
    autoscaling:
      min: 1
      max: 3
      targetGPUMemory: 80%
    ```

3.  **Wire Orchestrator to llm-d API** (30 mins):

    - Identify Orchestrator backend selection logic
    - Map tier names to InferencePool endpoints
    - Update environment variables

# ### **Phase 2: Helm Template Creation** (3 hours)

1.  **Create `templates/inferencepools.yaml`** (90 mins):

    ``` yaml
    {{- if .Values.llmd.enabled }}
# Micro Tier InferencePool
    apiVersion: llm-d.io/v1alpha1
    kind: InferencePool
    metadata:
      name: {{ include "fluxibri.fullname" . }}-inference-micro
      namespace: {{ .Values.global.namespace }}
    spec:
      modelName: {{ .Values.llmd.micro.model }}
      replicas: {{ .Values.llmd.micro.replicas }}
      backend:
        type: ollama
        image: {{ .Values.llmd.micro.image }}
      resources:
        {{- toYaml .Values.llmd.micro.resources | nindent 6 }}
      autoscaling:
        {{- toYaml .Values.llmd.micro.autoscaling | nindent 6 }}
    ---
# ... (repeat for small, big tiers)
    {{- end }}
    ```

2.  **Update `values.yaml`** (60 mins):

    ``` yaml
# llm-d Integration
    llmd:
      enabled: true
      gateway:
        className: "kgateway"  # or istio
        endpoint: "http://llmd-gateway.llm-d-system.svc.cluster.local"

      micro:
        enabled: true
        model: "Qwen/Qwen3-0.6B"
        replicas: 2
        image: "ollama/ollama:latest"
        resources:
          requests:
            cpu: "2000m"
            memory: "4Gi"
          limits:
            cpu: "4000m"
            memory: "8Gi"
        autoscaling:
          enabled: true
          minReplicas: 1
          maxReplicas: 4
          targetCPUUtilizationPercentage: 70

      small:
# ... similar structure

      big:
        enabled: true
        model: "mistralai/Mistral-7B-Instruct-v0.2"
        replicas: 1
        image: "vllm/vllm-openai:latest"
        resources:
          requests:
            nvidia.com/gpu: "1"
            memory: "16Gi"
          limits:
            nvidia.com/gpu: "1"
            memory: "24Gi"
        autoscaling:
          enabled: true
          minReplicas: 1
          maxReplicas: 3
          targetGPUMemoryPercentage: 80
    ```

3.  **Create Gateway HTTPRoute** (30 mins):

    ``` yaml
# templates/llmd-httproute.yaml
    apiVersion: gateway.networking.k8s.io/v1
    kind: HTTPRoute
    metadata:
      name: {{ include "fluxibri.fullname" . }}-llmd
    spec:
      parentRefs:
      - name: llmd-gateway
        namespace: llm-d-system
      rules:
      - matches:
        - path:
            type: PathPrefix
            value: /v1/
        backendRefs:
        - group: llm-d.io
          kind: InferencePool
          name: {{ include "fluxibri.fullname" . }}-inference-micro
          weight: 33
        - group: llm-d.io
          kind: InferencePool
          name: {{ include "fluxibri.fullname" . }}-inference-small
          weight: 33
        - group: llm-d.io
          kind: InferencePool
          name: {{ include "fluxibri.fullname" . }}-inference-big
          weight: 34
    ```

# ### **Phase 3: Integration & Testing** (2 hours)

1.  **Update Orchestrator configuration** (45 mins):

    ``` yaml
# values.yaml - orchestrator section
    orchestrator:
      env:
# REMOVE:
# LOCALAI_URL: "http://localai:8080"
# OLLAMA_URL: "http://ollama:11434"

# ADD:
        LLMD_GATEWAY_URL: "http://llmd-gateway.llm-d-system.svc.cluster.local"
        LLMD_MICRO_ENDPOINT: "/v1/inference/micro"
        LLMD_SMALL_ENDPOINT: "/v1/inference/small"
        LLMD_BIG_ENDPOINT: "/v1/inference/big"
    ```

2.  **Deploy to kind cluster** (45 mins):

    ``` bash
# Load images
    kind load docker-image localhost:5000/fluxibri-orchestrator:bc04585a --name fluxibri-test
    kind load docker-image ollama/ollama:latest --name fluxibri-test
    kind load docker-image vllm/vllm-openai:latest --name fluxibri-test

# Install llm-d CRDs
    kubectl apply -f https://raw.githubusercontent.com/llm-d/llm-d/main/config/crd/bases/

# Helm upgrade
    helm upgrade fluxibri ./deploy/helm/fluxibri \
      --namespace fluxibri \
      --set llmd.enabled=true \
      --set storage.warpCore.enabled=false
    ```

3.  **Validate deployment** (30 mins):

    ``` bash
# Check InferencePools created
    kubectl get inferencepools -n fluxibri

# Check pods running
    kubectl get pods -n fluxibri -l app.kubernetes.io/component=inference

# Test inference via Orchestrator
    kubectl port-forward -n fluxibri svc/orchestrator 9000:9000
# (in separate terminal)
    grpcurl -plaintext -d '{"model":"auto","prompt":"hello"}' \
      localhost:9000 orchestrator.Orchestrator/Generate
    ```

# ### **Phase 4: Documentation** (1 hour)

1.  **Update COMPLETE_SETUP_GUIDE.md** (30 mins):
    - Add llm-d deployment section
    - Update architecture diagrams
    - Document InferencePool configuration
2.  **Create llm-d integration guide** (30 mins):
    - File: `docs/how-to/deploy/LLM_D_Integration_Guide.md`
    - Prerequisites (K8s cluster, Gateway API)
    - Step-by-step Helm deployment
    - Troubleshooting common issues

# ## **Success Criteria**

-   [ ] 3 InferencePool CRs created (micro, small, big)
-   [ ] Gateway HTTPRoute configured
-   [ ] Orchestrator successfully routes to llm-d endpoints
-   [ ] Autoscaling works (test with load)
-   [ ] Documentation complete and tested

# ## **Deliverables**

1.  `deploy/helm/fluxibri/templates/inferencepools.yaml` (\~200 lines)
2.  `deploy/helm/fluxibri/templates/llmd-httproute.yaml` (\~50 lines)
3.  Updated `deploy/helm/fluxibri/values.yaml` (llmd section, \~100
    lines)
4.  Updated orchestrator env vars
5.  Integration guide documentation
6.  Test results from kind cluster deployment

------------------------------------------------------------------------

# # 🟡 **TASK 3: Research Whisper Integration with llm-d (MID)**

**Assignee**: Mid-Level Developer **Priority**: MEDIUM **Estimated
Time**: 4-6 hours **Skills**: Audio ML models, Kubernetes, research,
documentation **Difficulty**: ⭐⭐⭐☆☆

# ## **Objective**

Research best practices for integrating Whisper STT (Speech-to-Text)
into Kubernetes-native inference architecture and propose integration
with llm-d.

# ## **Current State**

Fluxibri's voice service uses: - **Standalone Whisper binary**
(`WHISPER_BIN=/path/to/whisper`) - **Direct model loading**
(`WHISPER_MODEL_PATH=/path/to/model.bin`) - **No orchestration** (runs
on same host as Fluxibri services)

**Limitations**: - Not scalable (single instance) - No load balancing -
No GPU acceleration support - Manual model management

# ## **Research Questions**

1.  **Does vLLM support Whisper/audio models?**
    - Check vLLM documentation for multimodal support
    - Investigate if vLLM can handle audio input
    - Benchmark performance vs standalone Whisper
2.  **Alternative: Dedicated Whisper InferencePool**
    - Create separate InferencePool for Whisper
    - Use Whisper.cpp or Faster-Whisper as backend
    - Integrate with llm-d Inference Gateway
3.  **Best practices for STT in K8s**
    - Survey existing implementations (WhisperX, Faster-Whisper)
    - Evaluate OpenAI-compatible API wrappers
    - Consider batch vs streaming inference

# ## **Research Deliverables**

1.  **Technical Report**
    (`docs/technical/architecture/Whisper_LLM_D_Integration.md`):
    - Current state analysis
    - 3 integration options with pros/cons
    - Recommended approach with justification
    - Implementation roadmap
2.  **POC Helm Template**
    (`deploy/helm/fluxibri/templates/whisper-pool.yaml`):
    - InferencePool definition for Whisper
    - Service configuration
    - Resource requirements
3.  **Performance Benchmarks**:
    - Latency comparison (standalone vs InferencePool)
    - Throughput under load
    - Resource utilization

# ## **Estimated Timeline**

  Phase                                    Time
  ---------------------------------------- -------------
  Research vLLM multimodal support         1.5 hours
  Investigate Whisper.cpp/Faster-Whisper   1.5 hours
  Create POC Helm template                 2 hours
  Benchmark & document findings            1 hour
  **Total**                                **6 hours**

------------------------------------------------------------------------

# # 📊 **Task Dependencies**

    Task 1 (Junior) → Task 2 (Senior) → Task 3 (Mid)
       ↓                  ↓                 ↓
    Remove LocalAI   Create llm-d    Research Whisper
                      templates       integration
                         ↓
                  Production-ready
                  K8s deployment

**Critical Path**: Task 2 (Senior) is the blocker for production K8s
deployment.

------------------------------------------------------------------------

# # 🎯 **Next Steps**

1.  **Junior Developer**: Start Task 1 (LocalAI removal) - **ETA: 2
    hours**
2.  **Senior Developer (AI Agent)**: Start Task 2 (InferencePool
    templates) - **ETA: 6-8 hours**
3.  **Mid Developer**: Wait for Task 2 completion, then start Task 3
    (Whisper research)

**Coordination**: - Junior task can proceed independently - Senior task
blocks Mid task (needs InferencePool pattern) - All tasks feed into
final architecture cleanup

------------------------------------------------------------------------

**Questions?** Comment on this document or ping in Slack #fluxibri-dev.
