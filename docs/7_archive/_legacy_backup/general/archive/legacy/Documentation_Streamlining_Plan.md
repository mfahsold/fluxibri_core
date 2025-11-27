---
title: "Documentation Streamlining & Diagram Plan"
summary: Plan for consolidating Fluxibri documentation and adding diagrams.
updated: 2025-10-30
---

# Documentation Streamlining & Diagram Plan

# # Overview

This plan addresses two main goals: 1. **Add Diagrams**: Visual
architecture and flow diagrams starting from README.md 2. **Consolidate
Duplicates**: Merge or remove overlapping documentation

# # Phase 1: Add Comprehensive Diagrams

# ## 1.1 Root README Diagrams

**Location**: `README.md`

**Diagrams to Add**:

``` mermaid
graph TB
    User[User/Application] --> API[API Server<br/>:8100]
    API --> Orch[Orchestrator<br/>:9000]

    Orch --> Ret[Retriever<br/>:9001]
    Orch --> Web[Web Research<br/>SearxNG]
    Orch --> Latent[Latent Reasoner<br/>Steering]

    Ret --> Warp[Warp-Core<br/>GPU Decode]
    Ret --> Redis[(Redis<br/>Fallback)]

    Web --> Extract[Content<br/>Extractor]
    Web --> Search[SearxNG<br/>Client]

    Orch --> Rerank[Reranker<br/>RRF/ONNX]
    Rerank --> Workers[Workers<br/>Micro/Small/Big]

    Workers --> LLM[LLM<br/>llama.cpp]
    Latent -.Steering.-> LLM

    style Warp fill:#f9f,stroke:#333
    style Latent fill:#ff9,stroke:#333
    style Web fill:#9f9,stroke:#333
```

# # Next Consolidation Targets (2025-10-30)

-   **Phase 2 archive**: mirror the Phase 1 structure for remaining
    `phase2_implementation` docs to simplify navigation.
-   **Status logs cleanup**: curate `docs/general/archive/status/` and
    `status_october_2025/` so recurring status snapshots are indexed in
    a single README. *(in progress; October 2025 README added)*
-   **Guide deduplication**: review `docs/technical/guides/*` for
    lingering quickstart or deployment duplicates now that the Complete
    Setup Guide is canonical.
-   **Reference refresh**: audit architecture and troubleshooting docs
    for Phase 3 references that should point at current code paths
    (e.g., worker cascade updates).

**Data Flow Diagram**:

``` mermaid
sequenceDiagram
    participant U as User
    participant A as API
    participant O as Orchestrator
    participant R as Retriever
    participant W as Web Research
    participant RR as Reranker
    participant LR as Latent Reasoner
    participant WK as Worker

    U->>A: POST /v1/chat/completions
    A->>O: Ask(query)

    par Parallel Retrieval
        O->>R: Retrieve(query, k=10)
        R-->>O: Local docs
    and
        O->>W: Search(query)
        W-->>O: Web results
    end

    O->>RR: Rerank(query, all_docs)
    RR-->>O: Top-K ranked

    O->>LR: Advise(query, complexity)
    LR-->>O: Steering advice

    O->>WK: Generate(prompt + steering)
    WK-->>O: Response tokens
    O-->>A: Stream response
    A-->>U: SSE events
```

# ## 1.2 Web Research Integration Diagram

**Location**: `docs/technical/guides/Web_Research_Integration.md`

``` mermaid
graph LR
    Q[Query] --> Analyzer{Query<br/>Analyzer}
    Analyzer -->|Needs Web| SearxNG
    Analyzer -->|Local Only| Skip

    SearxNG[SearxNG<br/>Client] --> Results[Search<br/>Results]
    Results --> Fetch[Fetch<br/>Content]
    Fetch --> Extract[Content<br/>Extractor]

    Extract --> Security[Security<br/>Filters]
    Security --> Clean[Clean &<br/>Normalize]
    Clean --> Cache[(Web<br/>Archive)]
    Cache --> Docs[Document<br/>List]
```

# ## 1.3 Reranking Pipeline Diagram

**Location**: `docs/technical/guides/Reranking_Integration.md`

``` mermaid
graph TB
    Docs[Retrieved<br/>Documents] --> Provider{Rerank<br/>Provider}

    Provider -->|overlap| Overlap[Lexical<br/>Overlap]
    Provider -->|rrf| RRF[Reciprocal<br/>Rank Fusion]
    Provider -->|onnx| ONNX[ONNX<br/>Cross-Encoder]
    Provider -->|llama-server| Llama[Llama<br/>Server]

    Overlap --> Score1[Score<br/>Documents]
    RRF --> Score2[Fuse<br/>Rankings]
    ONNX --> Score3[Deep<br/>Semantic]
    Llama --> Score4[LLM<br/>Scoring]

    Score1 --> Sort[Sort by<br/>Score]
    Score2 --> Sort
    Score3 --> Sort
    Score4 --> Sort

    Sort --> TopK[Top-K<br/>Documents]
```

# ## 1.4 Latent Reasoning System Diagram

**Location**: `docs/technical/guides/Latent_Reasoning_System.md`

``` mermaid
graph TB
    Query[Query] --> Analyze[Query<br/>Analyzer]
    Analyze --> Features[Extract<br/>Features]

    Features --> Complexity[Complexity<br/>Score]
    Features --> Math[Math<br/>Indicators]
    Features --> Reasoning[Reasoning<br/>Indicators]

    Complexity --> Policy[Steering<br/>Policy]
    Math --> Policy
    Reasoning --> Policy

    Policy --> Advice[Latent<br/>Advice]
    Advice --> Layers[Layer<br/>Range]
    Advice --> Gain[Steering<br/>Gain]
    Advice --> Vector[Steering<br/>Vector]

    Layers --> Apply[Apply to<br/>llama.cpp]
    Gain --> Apply
    Vector --> Apply

    Apply --> Hook[C Hooks:<br/>steer.c]
    Hook --> Hidden[Hidden<br/>States]
    Hidden --> Enhanced[h' = h + α·v]
```

# ## 1.5 Documentation Navigation Map

**New File**: `docs/Documentation_Map.md`

``` mermaid
graph TD
    README[📘 README.md<br/>Start Here] --> Quick[🚀 Quickstart<br/>Installation Guide]
    README --> Arch[🏗️ Architecture<br/>Overview]

    Quick --> DevUp[👨‍💻 Dev Up<br/>Workflow]
    Quick --> Install[📦 Installation<br/>Scripts]

    Arch --> Services[⚙️ Core Services]
    Arch --> Warp[🌀 Warp-Core<br/>Concepts]
    Arch --> Web[🌐 Web Research]
    Arch --> Rerank[📊 Reranking]
    Arch --> Latent[🧠 Latent<br/>Reasoning]

    Services --> Orch[Orchestrator<br/>API]
    Services --> Ret[Retriever<br/>API]
    Services --> Work[Workers]

    Web --> SearxNG[SearxNG<br/>Client]
    Web --> Extract[Content<br/>Extraction]

    Rerank --> RRF[RRF Guide]
    Rerank --> ONNX[ONNX Guide]

    Latent --> Steering[Steering<br/>Guide]
    Latent --> Hooks[C Hooks<br/>Reference]

    README --> Config[⚙️ Configuration]
    Config --> EnvVars[Environment<br/>Variables]
    Config --> Models[Model<br/>Setup]

    README --> Trouble[🔧 Troubleshooting]
    Trouble --> CGO[CGO Issues]
    Trouble --> Redis[Redis Issues]
    Trouble --> TLS[TLS Setup]

    style README fill:#e1f5fe
    style Quick fill:#fff3e0
    style Arch fill:#f3e5f5
    style Config fill:#e8f5e9
    style Trouble fill:#ffebee
```

# # Phase 2: Identify & Consolidate Duplicates

# ## 2.1 Duplicate Files Found

**Quickstart/Setup Guides** (Multiple overlapping): 1. `README.md` -
Main quickstart 2. `docs/how-to/quickstart/COMPLETE_SETUP_GUIDE.md` -
Detailed guide 3. `docs/technical/guides/Dev_Up_Workflow.md` - Development
workflow 4. `docs/technical/guides/Setup_Options.md` - Setup options 5.
`docs/snippets/quickstart_commands.md` - Command snippets

**Recommendation**: - **KEEP**: `README.md` (high-level),
`docs/how-to/quickstart/COMPLETE_SETUP_GUIDE.md` (detailed) - **MERGE INTO
COMPLETE_SETUP_GUIDE.md**: `Dev_Up_Workflow.md`, `Setup_Options.md`
*(completed 2025-10-30)* - **KEEP AS SNIPPET**: `quickstart_commands.md`
(included in other docs)

**Architecture Overviews** (Multiple high-level docs): 1.
`docs/technical/concepts/highlevelarchitecture.md` 2.
`docs/technical/architecture/Build_And_Distribution_Architecture.md` 3.
`README.md` - Architecture section 4.
`Product_Requirements_Document.md` - Architecture section

**Recommendation**: - **KEEP**: `README.md` (overview with diagram) -
**KEEP**: `highlevelarchitecture.md` (detailed concepts) - **KEEP**:
`Build_And_Distribution_Architecture.md` (build-specific) - **UPDATE
PRD**: Reference the other docs instead of duplicating

**Model Setup/Download** (Overlapping content): 1.
`docs/technical/guides/Model_Download.md` 2.
`docs/technical/guides/Model_Overview.md` 3.
`docs/technical/guides/Model_Setup.md` (if exists)

**Recommendation**: - **MERGE INTO**: Single `Model_Setup_Guide.md` -
Include download, overview, and configuration

**Redis/Database** (Multiple guides): 1.
`docs/technical/guides/Cobra_Redis_Overview.md` 2. Various Redis
mentions in other guides

**Recommendation**: - **CONSOLIDATE**: Create single
`Redis_Configuration.md` - Remove duplicate Redis setup instructions
from other guides

# ## 2.2 Consolidation Actions

# ### Action 1: Merge Quickstart Guides

Create comprehensive
`docs/how-to/quickstart/COMPLETE_SETUP_GUIDE.md` *(completed
2025-10-30)*: - Introduction & Prerequisites - Automatic Installation
(quickstart.sh) - Manual Installation Steps - Development Workflow -
Setup Options & Customization - Troubleshooting

Remove/Archive: - `Dev_Up_Workflow.md` (merged 2025-10-30) -
`Setup_Options.md` (merged 2025-10-30)

# ### Action 2: Create Model Management Guide

New file: `docs/technical/guides/Model_Management.md`

Merge from: - `Model_Download.md` - `Model_Overview.md` - Scattered
model setup instructions

Sections: - Model Overview & Comparison - Download & Verification -
Configuration & Environment Variables - Troubleshooting

# ### Action 3: Consolidate Architecture Docs

Update existing files: - `README.md`: Add comprehensive architecture
diagram (Mermaid) - `highlevelarchitecture.md`: Reference README
diagram, add detailed explanations -
`Build_And_Distribution_Architecture.md`: Keep build-specific, reference
main arch

Remove duplicate architecture explanations from: -
`Product_Requirements_Document.md` (link to arch docs instead) - Various
guide prologues

# ### Action 4: Create Redis/Database Guide

New file: `docs/technical/guides/Redis_Configuration.md`

Content: - Redis installation & configuration - Pool settings &
performance tuning - Sentinel setup - RedisSearch configuration -
Troubleshooting connection issues

Remove Redis setup from: - Various scattered guides - Replace with links
to centralized guide

# ## 2.3 Documentation Structure Improvements

# ### New Organization

    docs/
    ├── README.md (📍 START HERE with nav map)
    ├── Documentation_Map.md (Visual guide)
    │
    ├── getting-started/
    │   ├── Quickstart.md (Comprehensive guide)
    │   ├── Installation.md
    │   └── First_Steps.md
    │
    ├── technical/
    │   ├── architecture/
    │   │   ├── Overview.md (with diagrams)
    │   │   ├── Services.md
    │   │   ├── Data_Flow.md
    │   │   └── Build_Distribution.md
    │   │
    │   ├── guides/
    │   │   ├── Model_Management.md (consolidated)
    │   │   ├── Redis_Configuration.md (consolidated)
    │   │   ├── Web_Research_Integration.md
    │   │   ├── Reranking_Integration.md
    │   │   ├── Latent_Reasoning_System.md
    │   │   └── ... (other guides)
    │   │
    │   ├── reference/
    │   │   ├── API_Documentation.md
    │   │   ├── Environment_Variables.md
    │   │   └── CLI_Reference.md
    │   │
    │   └── concepts/
    │       ├── Warp_Core_Overview.md
    │       ├── Latent_Space_Computing.md
    │       └── ...
    │
    └── operations/
        ├── Deployment.md
        ├── Monitoring.md
        └── Troubleshooting.md

# # Phase 3: Implementation Steps

# ## Step 1: Add Diagrams (Priority: High)

1.  ✅ Add main architecture diagram to README.md
2.  ✅ Add data flow sequence diagram to README.md
3.  ✅ Add web research pipeline to Web_Research_Integration.md
4.  ✅ Add reranking flow to Reranking_Integration.md
5.  ✅ Add latent reasoning to Latent_Reasoning_System.md
6.  ✅ Create Documentation_Map.md with navigation diagram

# ## Step 2: Consolidate Content (Priority: Medium)

1.  Create Model_Management.md (merge 3 files)
2.  Create Redis_Configuration.md (consolidate scattered content)
3.  Update COMPLETE_SETUP_GUIDE.md (merge Dev_Up_Workflow)
4.  Remove duplicate architecture sections from PRD

# ## Step 3: Update Cross-References (Priority: Medium)

1.  Update all links pointing to merged/moved files
2.  Add "See Also" sections with diagram links
3.  Ensure AGENTS.md references are current

# ## Step 4: Validation (Priority: High)

1.  Check all internal links
2.  Verify diagrams render correctly in GitHub
3.  Test navigation flow from README
4.  Run pre-commit hooks

# # Success Criteria

-   ✅ Every major documentation file has relevant diagrams
-   ✅ No duplicate quickstart/setup content
-   ✅ Single source of truth for each major topic
-   ✅ Clear navigation from README to all docs
-   ✅ All diagrams render in GitHub and MkDocs
-   ✅ Zero broken internal links
-   ✅ Documentation passes pre-commit checks

# # Timeline

-   **Phase 1 (Diagrams)**: 2-3 hours
-   **Phase 2 (Consolidation)**: 3-4 hours
-   **Phase 3 (Implementation)**: 4-5 hours
-   **Total**: \~10 hours of focused work

# # Next Steps

1.  Review and approve this plan
2.  Begin Phase 1 with diagram implementation
3.  Create backup branch before consolidation
4.  Implement changes incrementally
5.  Update CHANGELOG.md with all changes

# # Notes

-   All diagrams use Mermaid for GitHub compatibility
-   Backup files before deletion (move to `docs/archive/` first)
-   Update CHANGELOG.md for all consolidation actions
-   Reference AGENTS.md in commit messages
