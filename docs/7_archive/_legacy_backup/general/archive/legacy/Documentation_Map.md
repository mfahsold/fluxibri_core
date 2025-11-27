---
title: "Documentation Navigation Map"
summary: High-level visual map showing how Fluxibri documentation is organized for quick discovery.
updated: 2025-10-31
---

# Documentation Navigation Map

# # Start Here: Documentation Structure

``` mermaid
graph TD
    START[🏠 START HERE<br/>README.md] --> QUICK[🚀 Getting Started]
    START --> ARCH[🏗️ Architecture]
    START --> CONFIG[⚙️ Configuration]
    START --> TROUBLE[🔧 Troubleshooting]

    QUICK --> QInstall[📦 Quickstart<br/>Installation Guide]
    QUICK --> QDev[👨‍💻 Dev Up<br/>Workflow]
    QUICK --> QFirst[🎯 First Steps]

    ARCH --> AOverview[📊 System<br/>Architecture]
    ARCH --> AServices[⚙️ Core Services]
    ARCH --> AWarp[⚡ Warp-Core<br/>Retrieval]
    ARCH --> AWeb[🔍 Web Research]
    ARCH --> ARerank[📊 Reranking]
    ARCH --> ALatent[🧠 Latent<br/>Reasoning]

    AServices --> SOrch[🎯 Orchestrator<br/>API]
    AServices --> SRet[📚 Retriever<br/>API]
    AServices --> SWork[⚙️ Workers]
    AServices --> SAPI[🌐 API Server]

    AWarp --> WConcept[💡 Warp-Core<br/>Concepts]
    AWarp --> WIntegration[🔧 Integration<br/>Guide]
    AWarp --> WBench[📈 Benchmarks]

    AWeb --> WSearx[🔎 SearxNG<br/>Client]
    AWeb --> WExtract[📄 Content<br/>Extraction]
    AWeb --> WGuide[📖 Integration<br/>Guide]

    ARerank --> ROverlap[⚡ Overlap<br/>Reranking]
    ARerank --> RRRF[🔄 RRF<br/>Fusion]
    ARerank --> RONNX[🧠 ONNX<br/>Cross-Encoder]
    ARerank --> RGuide[📖 Integration<br/>Guide]

    ALatent --> LSteering[🎯 Activation<br/>Steering]
    ALatent --> LHooks[⚡ C Hooks<br/>Reference]
    ALatent --> LGuide[📖 System<br/>Guide]

    CONFIG --> CEnv[🔑 Environment<br/>Variables]
    CONFIG --> CModels[🤖 Model<br/>Setup]
    CONFIG --> CRedis[💾 Redis<br/>Configuration]
    CONFIG --> CTLS[🔒 TLS<br/>Setup]

    TROUBLE --> TQuick[❓ Quick<br/>Fixes]
    TROUBLE --> TCGO[🔧 CGO<br/>Issues]
    TROUBLE --> TRedis[💾 Redis<br/>Issues]
    TROUBLE --> TTLS[🔒 TLS<br/>Issues]
    TROUBLE --> TModel[🤖 Model<br/>Issues]
    TROUBLE --> TError[🚨 Error<br/>Handling]

    style START fill:#e1f5fe,stroke:#01579b,stroke-width:3px
    style QUICK fill:#fff3e0,stroke:#e65100,stroke-width:2px
    style ARCH fill:#f3e5f5,stroke:#4a148c,stroke-width:2px
    style CONFIG fill:#e8f5e9,stroke:#1b5e20,stroke-width:2px
    style TROUBLE fill:#ffebee,stroke:#b71c1c,stroke-width:2px
```

# # Quick Navigation by Task

# ## I Want To...

# ### Get Started

-   **Install Fluxibri**: →
    [`README.md#quickstart`](../README.md#quickstart) →
    [Complete Setup Guide](how-to/quickstart/COMPLETE_SETUP_GUIDE.md)
-   **Run First Query**: →
    [Complete Setup Guide](how-to/quickstart/COMPLETE_SETUP_GUIDE.md#-phase-3-bring-up-the-stack)
-   **Understand Architecture**: →
    [`README.md#architecture`](../README.md#architecture-overview)

# ### Configure & Customize

-   **Set Environment Variables**: → [Environment Variables
    Reference](technical/reference/Environment_Variables.md)
-   **Download Models**: → [Model
    Management](technical/guides/Model_Management.md)
-   **Configure Redis**: → [Redis
    Setup](technical/guides/Redis_Configuration.md) *(to be created)*
-   **Setup TLS**: → [TLS Setup Guide](technical/guides/TLS_Setup.md)

# ### Integrate Features

-   **Enable Web Research**: → [Web Research
    Integration](technical/guides/Web_Research_Integration.md)
-   **Setup Reranking**: → [Reranking
    Integration](technical/guides/Reranking_Integration.md)
-   **Use Latent Reasoning**: → [Latent Reasoning
    System](technical/guides/Latent_Reasoning_System.md)
-   **Configure Warp-Core**: → [Warp-Core
    Integration](technical/guides/Warp_Core_Integration_Guide.md)

# ### Develop & Extend

-   **API Reference**: → [API
    Documentation](technical/reference/API_Documentation.md)
-   **gRPC Services**: → [Core Services
    API](technical/guides/Core_Services_API_Overview.md)
-   **Worker Development**: → [Worker
    Guide](technical/guides/Worker_Development.md) *(if exists)*
-   **Plugin Architecture**: → [Plugin
    Concepts](technical/concepts/Plugin_Architecture.md)

# ### Deploy & Operate

-   **Deploy Single Node**: →
    [Complete Setup Guide](how-to/quickstart/COMPLETE_SETUP_GUIDE.md#-phase-3-bring-up-the-stack)
-   **Deploy Cluster**: → [Distributed Cluster
    Quickstart](technical/guides/Distributed_Cluster_Quickstart.md)
-   **Setup Monitoring**: → [Monitoring
    Guide](technical/guides/Monitoring.md) *(if exists)*
-   **Configure Energy Mode**: → [Energy
    Management](technical/concepts/Energy_Management.md) *(if exists)*

# ### Troubleshoot

-   **General Troubleshooting**: → [Troubleshooting
    Guide](technical/guides/Troubleshooting.md)
-   **Error Handling & Recovery**:
    - [Error Codes
        Reference](technical/reference/Error_Codes_Reference.md) -
        Complete catalog of error types and recovery procedures
    - [Production Troubleshooting
        Guide](technical/guides/Troubleshooting_Production.md) -
        Step-by-step troubleshooting procedures
    - [Error Handling Runbook](operations/Error_Handling_Runbook.md) -
        On-call incident response procedures
    - [Understanding Error
        Classification](technical/guides/Understanding_Error_Classification.md) -
        Deep dive into the error system
-   **CGO/llama.cpp Issues**: → [LlamaCPP
    Setup](technical/guides/LlamaCPP_Setup.md)
-   **Redis Connection Issues**: → Environment Variables → Redis section
-   **TLS Certificate Issues**: → [TLS Setup
    Guide](technical/guides/TLS_Setup.md)
-   **Model Loading Issues**: → [Model
    Management](technical/guides/Model_Management.md)

# # Documentation by Category

# ## 📚 Core Concepts

-   [Warp-Core Overview](technical/concepts/Warp_Core_Short_Overview.md)
-   [Latent Space
    Computing](technical/concepts/Latent_Space_Computing.md) *(if
    exists)*
-   [High-Level
    Architecture](technical/concepts/highlevelarchitecture.md)
-   [Deep Research](technical/concepts/Deep_Research.md)

# ## 🔧 Technical Guides

-   [Complete Setup Guide](how-to/quickstart/COMPLETE_SETUP_GUIDE.md)
-   [Dev Up Workflow](technical/guides/Dev_Up_Workflow.md)
-   [Web Research
    Integration](technical/guides/Web_Research_Integration.md)
-   [Reranking Integration](technical/guides/Reranking_Integration.md)
-   [Latent Reasoning
    System](technical/guides/Latent_Reasoning_System.md)
-   [Warp-Core
    Integration](technical/guides/Warp_Core_Integration_Guide.md)
-   [LlamaCPP Setup](technical/guides/LlamaCPP_Setup.md)
-   [Multi-Arch Build](technical/guides/Multi_Arch_Build.md)
-   [Distributed Cluster
    Quickstart](technical/guides/Distributed_Cluster_Quickstart.md)
-   [Overlay Network
    Quickstart](technical/guides/Overlay_Network_Quickstart.md)

# ## 📖 Reference Documentation

-   [API Documentation](technical/reference/API_Documentation.md)
-   [Environment
    Variables](technical/reference/Environment_Variables.md)
-   [CLI Reference](technical/reference/generated/cli/)
-   [gRPC Services](technical/guides/Core_Services_API_Overview.md)
-   [Fluxibri Interface
    Documentation](technical/reference/Fluxibri_Interface_Documentation.md)

# ## 🏗️ Architecture & Design

-   [Build and Distribution
    Architecture](technical/architecture/Build_And_Distribution_Architecture.md)
-   [System Architecture Diagram](../README.md#architecture-overview)
    *(with Mermaid)*
-   [Data Flow Diagram](../README.md#data-flow) *(with Mermaid)*

# ## 📋 Product & Planning

-   [Product Requirements Document](Product_Requirements_Document.md)
-   [Backlog](general/backlog.md)
-   [Future Ideas](FutureIdeas.md)
-   [Plans](technical/plans/)

# ## 🗃️ Historical Archives

-   [Phase 1 Archive Index](general/archive/phase1/PHASE1_DOCUMENTATION_INDEX.md)
-   [Phase 2 Archive Index](general/archive/phase2_implementation/PHASE2_DOCUMENTATION_INDEX.md)
-   [Cascade Execution Archive](general/archive/cascade/CASCADE_EXECUTION_DOCUMENTATION_INDEX.md)
-   [Status & Logs Overview](general/status/README.md)

# ## 🤝 Contributing

-   [Contributing Guide](CONTRIBUTING.md)
-   [Code of Conduct](CODE_OF_CONDUCT.md)
-   [Commit Guidelines](contributing/Commit_Guidelines.md)
-   [Agent Guidelines](AGENTS.md)

# # File Organization

    docs/
    ├── README.md                          # 📍 Documentation index
    ├── Documentation_Map.md               # 🗺️ This file
    ├── Documentation_Update_Summary.md    # 📝 Recent changes
    ├── AGENTS.md                          # 🤖 AI agent rules
    │
    ├── technical/
    │   ├── architecture/                  # 🏗️ Architecture docs
    │   ├── concepts/                      # 💡 Design concepts
    │   ├── guides/                        # 🔧 How-to guides
    │   │   ├── Web_Research_Integration.md
    │   │   ├── Reranking_Integration.md
    │   │   ├── Latent_Reasoning_System.md
    │   │   └── ...
    │   ├── reference/                     # 📖 Reference docs
    │   │   ├── API_Documentation.md
    │   │   ├── Environment_Variables.md
    │   │   └── generated/cli/
    │   └── plans/                         # 📋 Implementation plans
    │
    ├── general/                           # 📚 General docs
    │   ├── backlog.md
    │   └── SRS.md
    │
    ├── business/                          # 💼 Business docs
    │   ├── marketing/
    │   └── strategy/
    │
    └── contributing/                      # 🤝 Contributor docs
        ├── Commit_Guidelines.md
        └── README.md

# # Navigation Tips

1.  **Start with README.md**: Overview and quickstart
2.  **Follow the diagrams**: Visual guides in architecture docs
3.  **Use search**: GitHub search or `grep` in docs/
4.  **Check cross-references**: "See Also" sections link related docs
5.  **Refer to AGENTS.md**: For contribution and documentation rules

# # Recently Added Documentation

-   ✨ **Error Codes Reference** (2025-10-28)
-   ✨ **Troubleshooting Production Guide** (2025-10-28)
-   ✨ **Error Handling Runbook** (2025-10-28)
-   ✨ **Understanding Error Classification** (2025-10-28)
-   ✨ **Web Research Integration Guide** (2025-10-01)
-   ✨ **Reranking Integration Guide** (2025-10-01)
-   ✨ **Latent Reasoning System Guide** (2025-10-01)
-   ✨ **Environment Variable Reference** (2025-10-01)
-   ✨ **Documentation Update Summary** (2025-10-01)

# # Diagrams Index

All major documentation now includes Mermaid diagrams:

-   **README.md**: System architecture + data flow sequence
-   **Web Research Integration**: Pipeline + extraction flow
-   **Reranking Integration**: Pipeline + two-stage approach
-   **Latent Reasoning System**: Reasoning pipeline + steering
    mechanism + query-adaptive

# # Need Help?

-   **Can't find something?**: Check [Documentation
    Structure](Documentation_Structure.md)
-   **Documentation unclear?**: File an issue or PR
-   **Want to contribute docs?**: See [AGENTS.md](AGENTS.md) and
    [Contributing Guide](CONTRIBUTING.md)

------------------------------------------------------------------------

**Last Updated**: 2025-10-31 **Maintainer**: Fluxibri Core Team
**Feedback**: Open an issue in the repository
