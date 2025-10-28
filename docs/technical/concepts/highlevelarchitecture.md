*A hummingbird flits through interconnected blossoms, weaving together
the latest innovations in local AI processing.*

Fluxibri orchestrates small language model workers on everyday hardware
with energy-aware scheduling, advanced web research capabilities, and
activation steering for efficient inference.

# # Complete Architecture Diagram

``` mermaid
graph TB
    User[User/Application<br/>OpenAI API] --> API[API Server<br/>:8100<br/>fasthttp]

    API --> Orch[Orchestrator<br/>:9000]
    Orch --> Rerank[Reranker<br/>Two-Stage RRF]<br/>Overlap/ONNX/Llama]

    par Parallel Retrieval & Research
        Orch --> Ret[Retriever<br/>:9001<br/>Warp-Core]
        Orch --> Web[Web Research<br/>SearxNG/Client]
        Orch --> Latent[Latent Reasoner<br/>Steering Policy]
    end

    Ret --> Context[Context Builder]<br/>Memvid/Redis]
    Web --> Extract[Content Extractor]<br/>Readability
    Latent --> Steer[Activation Steering]<br/>llama.cpp hooks]

    Orch --> Workers[Workers<br/>Micro/Small/Big/Voice]
    Rerank --> Workers

    Workers --> LLM[LLM Backends<br/>llama.cpp/ONNX/VLLM<br/>GPU/Vulkan/CPU]

    Context --> Arch[(Archives<br/>Redis/Memvid)]
    Web --> Arch
    Workers --> Redis[(Redis<br/>Queues/Streams)]

    Orch --> Hive[Hive Multi-Tenant]<br/>Shared Workers]
    Hive --> Workers

    style Ret fill:#fff3e0,stroke:#ff9800
    style Web fill:#e8f5e9,stroke:#4caf50
    style Latent fill:#fce4ec,stroke:#e91e63
    style Workers fill:#e3f2fd,stroke:#2196f3
```

# # Core Components

# ## User Interface Layer

-   **API Server** (`:8100`): OpenAI-compatible REST API with streaming
    responses
-   **WebSocket Support**: Real-time communication for voice pipelines
-   **Authentication**: TLS-enabled with optional API key validation

# ## Orchestration Layer

-   **Orchestrator** (`:9000`): Energy-aware job scheduling with query
    preprocessing
-   **Energy Manager**: Power budget allocation based on grid signals
    and battery state
-   **Cascade Mechanics**: Intelligent fallback between worker tiers
    (pico→micro→small→big)
-   **Hive Mode**: Multi-tenant shared worker pools for enterprise
    deployments

# ## Intelligence Layer

# ### **Retriever System**

-   **Warp-Core**: SIMD-accelerated ANN vector search with PQ
    compression
-   **Memvid**: Hardware-encoded video storage for embedding archives
-   **Context Building**: Sentence-level context packing with LRU
    caching

# ### **Web Research Integration**

-   **SearxNG Client**: Privacy-respecting metasearch (Brave/others
    supported)
-   **Content Extraction**: Readability-based HTML cleanup with security
    filters
-   **Citation Metadata**: Source attribution and confidence scoring
-   **Planner Integration**: Automatically triggered web research for
    complex queries

# ### **Latent Reasoning System**

-   **Activation Steering**: Dynamic query-adaptive inference with
    llama.cpp hooks
-   **Steering Vectors**: Pre-computed guidance for
    mathematical/reasoning tasks
-   **Layer Selection**: Automatic optimal layer range detection by
    complexity
-   **Minimal Overhead**: \<0.1ms/token latency impact

# ### **Reranking Pipeline**

-   **Two-Stage Process**: Fast lexical pre-filtering + deep semantic
    scoring
-   **Multiple Providers**: RRF fusion, ONNX cross-encoders, local LLM
    ranking
-   **Parallel Execution**: Concurrent reranking with worker selection
    by capability

# ## Execution Layer

# ### Worker Hierarchy

-   **Worker Micro** (`jobs.micro`): Pico devices (Raspberry Pi, 8GB
    RAM)
-   **Worker Small** (`jobs.small`): Laptops/desktops (16-32GB RAM, CPU)
-   **Worker Big** (`jobs.big`): Servers (64GB+ RAM, discrete GPUs)
-   **Worker Voice** (`jobs.voice`): Specialized
    speech-to-text/text-to-speech nodes

# ### Backend Adapters

-   **Llama.cpp**: Primary backend with GGML quantization
-   **ONNX Runtime**: Cross-platform inference with hardware
    acceleration
-   **VLLM**: GPU-optimized batch processing
-   **Hybrid Execution**: CPU/GPU/Vulkan path selection by energy
    profile

# ## Data & Communication Layer

# ### **Redis Ecosystem**

-   **Job Queues**: Reliable task distribution with persistence
-   **Stream Processing**: High-throughput event streaming for telemetry
-   **Search Integration**: RedisSearch for metadata queries
-   **Session Storage**: Conversation continuity across API restarts

# ### **Storage Options**

-   **Memvid Video Stores**: Energy-efficient embedding archival
-   **Warp-Core IVF**: Inverted file system for fast approximate search
-   **Context Archives**: Compressed document chunks with deduplication
-   **Model Caching**: Shared model storage with automatic validation

# ### **Communication**

-   **gRPC**: Efficient service-to-service communication
-   **Protocol Buffers**: Strongly typed message schemas
-   **Load Balancing**: Automatic service discovery and health checks
-   **Backchannel**: Bidirectional communication for tool calling

# # Key Capabilities

# ## Energy-Aware Processing

-   **Grid Integration**: Adapts to electricity pricing and carbon
    intensity
-   **Battery Optimization**: Power budget management for off-grid
    deployments
-   **Cascade Logic**: Intelligently routes work to appropriately-sized
    workers
-   **Predictive Scheduling**: Matches compute intensity with available
    resources

# ## Intelligent Orchestration

-   **Query Complexity Analysis**: Automatic worker selection based on
    processing needs
-   **Session Continuity**: Persistent context across requests and
    failures
-   **Parallel Retrieval**: Simultaneous local and web knowledge sources
-   **Prompt Preprocessing**: Enhanced context packing with focus modes

# ## Research & Knowledge Integration

-   **Web Search**: Privacy-focused knowledge augmentation without cloud
    dependencies
-   **Citation Tracking**: Transparent source attribution throughout
    responses
-   **Deep Research**: Iterative web + local knowledge synthesis for
    complex queries
-   **Content Validation**: Security filtering and quality assessment

# ## Advanced Inference Techniques

-   **Latent Space Computing**: Efficient reasoning in compressed
    representation
-   **Activation Steering**: Guided inference for consistent behavior
-   **Multi-Modal Support**: Voice, text, and future multimedia
    processing
-   **Model Flexibility**: Automatic backend selection by model and
    hardware compatibility

# # Keeping llama fresh

Regularly sync the third-party sources to benefit from upstream fixes:

``` bash
scripts/setup_llama_cpp.sh --arch amd64
```

**Takeaway:** A clean build with the latest `llama.cpp` and `llama.cpp`
keeps our hummingbird in the air.
