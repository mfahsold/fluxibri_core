# Phase Naming Convention

# # Problem Statement

The documentation currently uses inconsistent phase naming conventions
across different components:

-   **Warp-Core Phases**: Phase 1, Phase 2, Phase 3, Phase 4, Phase 5
-   **Configuration Phases**: Phase 1, Phase 2, Phase 3, Phase 4
-   **Multi-Backend Phases**: Phase 0, Phase 1, Phase 2
-   **Web Research Phases**: Phase 0, Phase 1, Phase 2, Phase 3, Phase 4
-   **Latent Space Phases**: Phase 1, Phase 2, Phase 3, Phase 4, Phase 5

This creates confusion and violates DRY principles.

# # Solution: Standardized Phase Naming

# ## Core Project Phases

Use the following standardized phase naming convention across all
documentation:

  ------------------------------------------------------------------------
  Phase Code         Full Name         Description          Status
  ------------------ ----------------- -------------------- --------------
  **CORE-1**         Core              Basic functionality  ✅ Complete
                     Infrastructure    and interfaces       

  **CORE-2**         Core Features     Essential features   ✅ Complete
                                       implementation       

  **CORE-3**         Core Integration  Component            🔄 In Progress
                                       integration and      
                                       testing              

  **CORE-4**         Core Optimization Performance tuning   ⏳ Planned
                                       and optimization     

  **CORE-5**         Core Production   Production hardening ⏳ Planned
                                       and monitoring       
  ------------------------------------------------------------------------

# ## Component-Specific Phases

For component-specific development, use the component prefix:

  -----------------------------------------------------------------------
  Component               Phase Codes                 Example
  ----------------------- --------------------------- -------------------
  **Warp-Core**           `WARP-1` to `WARP-5`        WARP-1: SIMD
                                                      Implementation

  **Configuration**       `CONFIG-1` to `CONFIG-4`    CONFIG-1: Type
                                                      Safety

  **Multi-Backend**       `BACKEND-1` to `BACKEND-3`  BACKEND-1: vLLM
                                                      Integration

  **Web Research**        `WEB-1` to `WEB-4`          WEB-1: Provider
                                                      Integration

  **Latent Space**        `LATENT-1` to `LATENT-5`    LATENT-1: Model
                                                      Selection
  -----------------------------------------------------------------------

# # Migration Guide

# ## Before → After Examples

  -----------------------------------------------------------------------
  Before                  After                Reason
  ----------------------- -------------------- --------------------------
  "Phase 1: Quick Wins"   "CORE-1: Quick Wins" Clear project scope

  "Phase 2: SIMD"         "WARP-2: SIMD"       Clear component scope

  "Phase 1: Foundation"   "CONFIG-1:           Clear component scope
                          Foundation"          

  "Phase 0: Foundation"   "BACKEND-0:          Consistent numbering
                          Foundation"          
  -----------------------------------------------------------------------

# ## Implementation Priority

1.  **High Priority** (Immediate):
    - Update main README and overview documents
    - Update AGENTS.md and development guides
    - Update changelog entries
2.  **Medium Priority** (Next Sprint):
    - Update technical/concept documents
    - Update performance/optimization documents
    - Update plan documents
3.  **Low Priority** (Future):
    - Update test files and comments
    - Update internal documentation
    - Update archived documents

# # Usage Guidelines

# ## In Documentation

``` markdown
# # CORE-1: Quick Wins

This phase focuses on immediate improvements...

# # WARP-2: SIMD Implementation

The SIMD optimizations in this phase...

# # CONFIG-1: Type Safety ✅ Complete

Configuration type safety implementation...
```

# ## In Code Comments

``` go
// CORE-1: Add basic buffer pooling
// WARP-2: Implement SIMD distance functions
// CONFIG-1: Add Viper configuration loading
```

# ## In Commit Messages

``` bash
git commit -m "CORE-1: Add memory optimizations"
git commit -m "WARP-2: Implement AVX2 distance functions"
git commit -m "CONFIG-1: Add structured configuration"
```

# # Benefits

1.  **Clarity**: Immediately clear which component a phase belongs to
2.  **Consistency**: Uniform naming across all documentation
3.  **Maintainability**: Easier to track progress across components
4.  **Searchability**: Better grep/search results for specific phases
5.  **DRY Compliance**: Single naming convention instead of multiple
    systems

# # Related Documents

-   [Project Roadmap](../general/roadmap.md) - Overall project timeline
-   [Technical Roadmap](README.md) - Technical component roadmaps
-   [AGENTS.md](../../AGENTS.md) - Development workflow guidelines
-   [Changelog](../../CHANGELOG.md) - Phase completion tracking
