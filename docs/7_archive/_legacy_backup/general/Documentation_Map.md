---
title: "Fluxibri Documentation Map"
summary: Master navigation index for active how-to guides, infrastructure docs, and legacy references.
updated: 2025-11-11
---

# Documentation Map

*Complete navigation guide for all Fluxibri Core documentation*

## Update Highlights (Nov 2025)

- **Cline guides refreshed** → `docs/testing/CLINE_QUICKSTART.md` and
  `docs/testing/CLINE_COMPLETE_SETUP_GUIDE.md` now describe the
  KubeAI + Petals workflow end-to-end.
- **K3s worker expansion** → `docs/how-to/deploy/K3s_Worker_Node_Setup.md`
  explains how to add additional Raspberry Pi/desktop workers to the
  cluster with the new labels used by KubeAI.
- **Legacy llm-d catalog** → `docs/legacy/llm-d/README.md` groups all
  deprecated llm-d design/testing docs so they stay visible but do not
  clutter the active navigation.
- **Architecture refresh** → `docs/technical/architecture/ARCHITECTURE_CURRENT.md`
  documents the KubeAI gateway + Petals topology (production + experimental tiers).
- **Product Requirements** → `docs/general/Product_Requirements_Document.md`
  now reflects the KubeAI-first roadmap and links back to the legacy index.
- **Quick Start TL;DR** → `docs/1_tutorials/quickstart_tldr.md` gives the
  shortest onramp and links to the full setup guide.

# # 🎯 Overview

This documentation map serves as your complete guide to navigating the
Fluxibri documentation ecosystem. Whether you're deploying, integrating,
configuring, monitoring, scaling, or troubleshooting, this map will help
you find exactly what you need.

# # 📚 Documentation Structure

# ## How-to Guides (Practical Tasks)

Quick start guides for getting specific operational tasks done.

# ### Deploy & Setup

  --------------------------------------------------------------------------------------------------------
  Guide                                               Purpose                  Use Case
  --------------------------------------------------- ------------------------ ---------------------------
  [Single Node Quick                                  Complete one-command     New installations
  Setup](./how-to/deploy/single-node-quickstart.md)   setup                    

  [Setup                                              Installation and         Production deployment
  Workflows](./how-to/deploy/setup-workflows.md)      provisioning             

  [Multi-Zone                                         Distributed deployments  Enterprise setups
  Cluster](./how-to/deploy/multi-zone-cluster.md)                              

  [PCIe GPU                                           GPU workstation          High-performance
  Setup](./how-to/deploy/gpu-workstation-setup.md)    configuration            deployments
  --------------------------------------------------------------------------------------------------------

# ### Integration & Configuration

  ------------------------------------------------------------------------------------------------------------
  Guide                                                   Purpose                  Use Case
  ------------------------------------------------------- ------------------------ ---------------------------
  [Backend                                                Model backend            Performance tuning
  Selection](./how-to/integrate/backend-selection.md)     configuration            

  [Configuration                                          Config updates and       System upgrades
  Migration](./how-to/configure/migration-processes.md)   upgrades                 
  ------------------------------------------------------------------------------------------------------------

# ### Monitoring & Operations

  -------------------------------------------------------------------------------------------------------------
  Guide                                                    Purpose                  Use Case
  -------------------------------------------------------- ------------------------ ---------------------------
  [Health                                                  System observability     Production maintenance
  Monitoring](./how-to/monitor/health-dashboard.md)                                 

  [Problem                                                 Issue identification     Troubleshooting
  Diagnosis](./how-to/troubleshoot/problem-diagnosis.md)                            

  [Backup &                                                Data safety procedures   Disaster recovery
  Recovery](./how-to/troubleshoot/backup-recovery.md)                               
  -------------------------------------------------------------------------------------------------------------

# ### Scaling & Optimization

  -------------------------------------------------------------------------------------------------------
  Guide                                              Purpose                  Use Case
  -------------------------------------------------- ------------------------ ---------------------------
  [Workload                                          Load distribution        Performance optimization
  Balancing](./how-to/scale/workload-balancing.md)

  [GPU Resource                                      GPU utilization          Resource management
  Allocation](./how-to/scale/gpu-optimization.md)
  -------------------------------------------------------------------------------------------------------

# ### Architecture & Strategy (Current)

  ------------------------------------------------------------------------------------------------------------
  Reference                                                     Purpose                        Use Case
  ------------------------------------------------------------- ----------------------------------------------
  [ARCHITECTURE_CURRENT.md](./technical/architecture/ARCHITECTURE_CURRENT.md)  KubeAI + Petals architecture overview  Engineering/Platform

  [Product Requirements Document](./general/Product_Requirements_Document.md)  Canonical roadmap & differentiators    Product/Stakeholders
  ------------------------------------------------------------------------------------------------------------

# ### Historical Archives

  ---------------------------------------------------------------------------------------------------------------
  Index                                                                                           Focus
  ---------------------------------------------------------------------------------------------------------------
  [Phase 1 Archive](./archive/phase1/PHASE1_DOCUMENTATION_INDEX.md)                               Execution reports and readiness logs

  [Phase 2 Archive](./archive/phase2_implementation/PHASE2_DOCUMENTATION_INDEX.md)                Cleanup checklists and roadmap updates

  [Cascade Execution Archive](./archive/cascade/CASCADE_EXECUTION_DOCUMENTATION_INDEX.md)         Validation findings and session notes

  [Legacy llm-d Index](../legacy/llm-d/README.md)                                                 Catalog of deprecated llm-d guides/tests

  [Status & Developer Logs](./status/README.md)                                                   Monthly status directory map
  ---------------------------------------------------------------------------------------------------------------

# ## Technical Reference

Detailed technical specifications and API references.

# ### Core Components

  -----------------------------------------------------------------------------------------------------------
  Reference                                                     Purpose                Details
  ------------------------------------------------------------- ---------------------- ----------------------
  [Environment                                                  Complete config        All variables and
  Variables](./technical/reference/Environment_Variables.md)    reference              values

  [Commands](./technical/reference/Commands.md)                 CLI command catalog    Tool usage and
                                                                                       patterns

  [Warp-Core                                                    Vector indexing specs  Performance
  Performance](./technical/concepts/Warp_Core_Performance.md)                          characteristics

  [API Endpoints](./technical/reference/APIs.md)                Service interfaces     HTTP/gRPC APIs
  -----------------------------------------------------------------------------------------------------------

# ### Development & Tools

  ------------------------------------------------------------------------------------------------------------
  Reference                                                      Purpose                Details
  -------------------------------------------------------------- ---------------------- ----------------------
  [Testing Infrastructure](./technical/tests/README.md)          Test framework docs    Validation procedures

  [Benchmarking Tools](./technical/benchmarks/README.md)         Performance testing    Measurement standards

  [Build                                                         Compilation setup      Cross-platform builds
  Configuration](./technical/reference/Build_Configuration.md)                          
  ------------------------------------------------------------------------------------------------------------

# ## Technical Guides

Step-by-step technical implementation guides.

# ### System Architecture

  --------------------------------------------------------------------------------------------------------------------------------------------
  Guide                                                                                      Purpose                     Focus
  ------------------------------------------------------------------------------------------ --------------------------- ---------------------
  [High Level Architecture](./technical/concepts/highlevelarchitecture.md)                   System design overview      Component
                                                                                                                         relationships

  [Warp-Core                                                                                 Vector engine deep dive     Optimization
  System](./technical/warp_core/warp_core_system_optimizations_mathematical_foundation.md)                               foundations

  [Latent Space Computing](./technical/concepts/Latent_Space_Computing.md)                   Reasoning architecture      Token reduction

  [Multi-Backend Orchestration](./technical/concepts/Multi_Backend_Orchestrator.md)          Backend management          vLLM/llama.cpp
                                                                                                                         integration
  --------------------------------------------------------------------------------------------------------------------------------------------

# ### Development & Deployment

  ----------------------------------------------------------------------------------------------------------------------
  Guide                                                                Purpose                     Focus
  -------------------------------------------------------------------- --------------------------- ---------------------
  [Complete Setup Guide](./how-to/quickstart/COMPLETE_SETUP_GUIDE.md)  Development setup           Local development

  [Environment Setup](./technical/guides/Environment.md)               Platform configuration      Cross-platform
                                                                                                   support

  [Docker Compose                                                      Container orchestration     Deployment profiling
  Migration](./technical/guides/Docker_Compose_Migration.md)                                       

  [Local Registry Setup](./technical/guides/LocalContainerRegistry.md) Build artifact management   Multi-architecture
                                                                                                   support
  ----------------------------------------------------------------------------------------------------------------------

# ### Platform-Specific

  -------------------------------------------------------------------------------------------------------------
  Guide                                                     Purpose                   Targets
  --------------------------------------------------------- ------------------------- -------------------------
  [ARM64                                                    Apple Silicon / ARM       Mac M-series, ARM64
  Setup](./technical/guides/ARM64_LlamaServer_Setup.md)                               servers

  [GPU Vulkan                                               Vulkan graphics           Linux graphics stacks
  Setup](./technical/guides/GPU_Vulkan_Ubuntu2404_Fix.md)   acceleration              

  [Multi-Arch                                               Cross-platform            CPU/GPU architectures
  Builds](./technical/guides/Multi_Arch_Build.md)           compilation               
  -------------------------------------------------------------------------------------------------------------

# ## Business Documentation

Strategic and business planning materials.

# ### Strategy & Planning

  -----------------------------------------------------------------------------------------------------------
  Document                                                    Purpose                Audience
  ----------------------------------------------------------- ---------------------- ------------------------
  [Business Vision](./strategy/Fluxibri_Business_Vision.md)   Strategic direction    Founders, investors

  [Product                                                    Feature roadmap        Product team
  Requirements](./general/Product_Requirements_Document.md)                          

  [Roadmap](./general/roadmap.md)                             Implementation         Development team
                                                              timeline               

  [Backlog](./general/backlog.md)                             Feature planning       Engineering team
  -----------------------------------------------------------------------------------------------------------

# ### Business Development

  --------------------------------------------------------------------------------------------------
  Document                                              Purpose                  Focus
  ----------------------------------------------------- ------------------------ -------------------
  [Licensing                                            Monetization model       Business
  Strategy](./strategy/Licensing_Overview.md)                                    development

  [Competitive                                          Market analysis          Strategy team
  Landscape](./marketing/Orchestrator_Competition.md)                            

  [Marketing Plan](./marketing/Flux_Design_Strategy.md) Brand positioning        Marketing team
  --------------------------------------------------------------------------------------------------

# # 🔍 Finding Documentation by Role

# ## For Deploy Engineers

**Primary Focus**: System installation and provisioning 1. Start with →
[Setup Workflows](./how-to/deploy/setup-workflows.md) 2. Then → [Docker
Compose Migration](./technical/guides/Docker_Compose_Migration.md) 3.
Reference → [Local Registry
Setup](./technical/guides/LocalContainerRegistry.md)

# ## For Integration Engineers

**Primary Focus**: Backend configuration and performance 1. Start with →
[Backend Selection](./how-to/integrate/backend-selection.md) 2. Then →
[Multi-Backend Quick
Start](./technical/guides/Multi_Backend_Quick_Start.md) 3. Reference →
[Warp-Core Performance](./technical/concepts/Warp_Core_Performance.md)

# ## For Site Reliability Engineers

**Primary Focus**: System monitoring and incident response 1. Start with
→ [Health Monitoring](./how-to/monitor/health-dashboard.md) 2. Then →
[Problem Diagnosis](./how-to/troubleshoot/problem-diagnosis.md) 3.
Reference → [Environment
Variables](./technical/reference/Environment_Variables.md)

# ## For Development Engineers

**Primary Focus**: Contributing code and extending features 1. Start
with → [Contributing Guide](./../../CONTRIBUTING.md) 2. Then →
[Complete Setup Guide](./how-to/quickstart/COMPLETE_SETUP_GUIDE.md) 3.
Reference → [High Level
Architecture](./technical/concepts/highlevelarchitecture.md)

# # 📖 Reading Order by Experience Level

# ## New to Fluxibri

1.  **[Main README](./../../README.md)** - Overview and getting started
2.  **[System
    Characteristics](./../../README.md#system-characteristics)** - Core
    capabilities
3.  **[Single Node Setup](./how-to/deploy/single-node-quickstart.md)** -
    Hands-on experience
4.  **[High Level
    Architecture](./technical/concepts/highlevelarchitecture.md)** -
    System understanding

# ## Experienced Users

1.  **[How-to Guides](./how-to/)** - Specific operational tasks
2.  **[Technical Reference](./technical/reference/)** - Detailed
    specifications
3.  **[Business Strategy](./strategy/)** - Feature rationale and
    planning
4.  **[Source Code](./../../)** - Implementation details

# ## Contributors & Developers

1.  **[Contributing Guide](./../../CONTRIBUTING.md)** - Development
    workflow
2.  **[Testing Guide](./technical/tests/README.md)** - Quality assurance
3.  **[Technical Guides](./technical/guides/)** - Deep technical dives
4.  **[Business Planning](./general/roadmap.md)** - Feature contribution
    alignment

# # 🎯 Quick Links by Category

# ## Most Frequently Needed

-   [Troubleshooting](./how-to/troubleshoot/problem-diagnosis.md)
-   [Configuration
    Reference](./technical/reference/Environment_Variables.md)
-   [CLI Commands](./technical/reference/Commands.md)
-   [Performance Tuning](./how-to/scale/workload-balancing.md)

# ## Most Frequently Referenced

-   [Contributing Guide](./../../CONTRIBUTING.md)
-   [Environment Setup](./technical/guides/Environment.md)
-   [Build Process](./technical/reference/Build_Configuration.md)
-   [Testing Framework](./technical/tests/README.md)

# ## Advanced Technical Deep Dives

-   [Warp-Core
    Optimization](./technical/performance/Warp_Core_Optimization_Plan.md)
-   [Latent Reasoning](./technical/concepts/Latent_Space_Computing.md)
-   [Multi-Backend
    Architecture](./technical/architecture/Multi_Backend_Strategy.md)
-   [Vector Search
    Mathematics](./technical/warp_core/warp_core_system_optimizations_mathematical_foundation.md)

------------------------------------------------------------------------

*This documentation map is automatically maintained. Last updated:
2025-10-09*

📖 **Need to understand system design?** See [Explanation
guides](./technical/explanation/)

# # Navigation Help

-   **How-to Guides**: Step-by-step operations (this is what you're
    looking for 90% of the time)
-   **Technical Reference**: Detailed specifications and commands
-   **Technical Guides**: Deep technical implementation details
-   **Business Documentation**: Strategic planning and market
    positioning
