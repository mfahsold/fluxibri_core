---
title: "Documentation Diátaxis Strategy for Fluxibri"
updated: 2026-01-09
---

# Documentation Diátaxis Strategy for Fluxibri

Based on research into the Diátaxis documentation framework, this
document outlines a comprehensive strategy for restructuring Fluxibri's
documentation to better serve user needs and improve maintainability.

# # Strategy Decision

**Adopt Diátaxis Framework** for Fluxibri documentation with a
user-context-first approach, organizing content by what users need to
know rather than technical architecture.

# # Diátaxis Core Principles

The Diátaxis framework divides documentation into four distinct types:

1.  **Tutorials** - Learning-oriented lessons with concrete outcomes
2.  **How-to guides** - Task completion focused, assume working
    knowledge
3.  **Reference** - Technical descriptions for exact information
4.  **Explanation** - Understanding-oriented discussion of concepts

# # Current Documentation Assessment

# ## Weaknesses

-   Tech-driven organization (by system/component) rather than user
    context
-   Mixed documentation types within single pages
-   Scattering of similar information across multiple guides
-   Inconsistent depth and style

# ## Strengths

-   Strong technical depth in performance/optimization docs
-   Good coverage of setup/installation scenarios
-   Well-organized structure within individual documents

# # User Context Analysis

Fluxibri serves operations-focused user contexts (not training
contexts):

1.  **Operations Users** - Deploy and manage production Fluxibri
    instances
2.  **Integration Users** - Add backends, models, or custom features
3.  **Troubleshooting Users** - Debug issues and optimize performance
4.  **Configuration Users** - Set up environments and scaling
5.  **Monitoring Users** - Track system health and performance metrics

*Training in Fluxibri Core internals is not needed - the team already
understands the system.*

# # Proposed Diátaxis Structure (Pragmatic Focus)

# ## Diátaxis Reorganization Plan

    docs/
    ├── how-to/                 # Operational task completion
    │   ├── deploy/            # Setup and deployment scenarios
    │   ├── configure/         # Configuration and environment setup
    │   ├── monitor/           # Health monitoring and observability
    │   ├── scale/             # Performance tuning and scaling
    │   ├── troubleshoot/      # Issue diagnosis and resolution
    │   └── integrate/         # Adding backends and customizations
    │
    ├── reference/              # Operational technical specifications
    │   ├── cli/               # All CLI commands and flags
    │   ├── config/            # Environment variables and config files
    │   ├── api/               # gRPC/REST API references
    │   ├── metrics/           # Monitoring and telemetry specs
    │   └── backends/          # Available LLM backends and capabilities
    │
    └── explanation/            # Operational understanding
        ├── orchestration/     # How the scheduler and workers work
        ├── performance/       # Performance characteristics and trade-offs
        ├── architecture/      # Component interactions and data flow
        └── deployment/        # Deployment strategies and patterns

*Tutorials section removed - Fluxibri team doesn't need "learning
materials" for their own system.*

# ## Landing Page Hierarchy

    Home (docs/README.md)
    ├── How-to guides → Operational tasks
    │   ├── Deploy → Get Fluxibri running in your environment
    │   ├── Configure → Environment variables and settings
    │   ├── Monitor → Health checks and telemetry
    │   ├── Scale → Performance tuning and capacity planning
    │   ├── Troubleshoot → Diagnose and fix issues
    │   └── Integrate → Add backends and customizations
    │
    ├── Reference → Technical specifications
    │   ├── CLI Reference → Command-line interface guide
    │   ├── Configuration → Environment variables and settings
    │   ├── API Reference → gRPC/REST APIs
    │   ├── Metrics → Monitoring and observability data
    │   └── Backends → LLM backend specifications
    │
    └── Explanation → Operational understanding
        ├── Orchestration → How scheduling and workers operate
        ├── Performance → Response times, throughput, scaling
        ├── Architecture → Component interactions and data flow
        └── Deployment → Infrastructure and environment patterns

# # Implementation Phases (Streamlined)

# ## Phase 1: Foundation (Weeks 1-2)

-   Create streamlined Diátaxis structure (no tutorials)
-   Set up navigation templates for operational focus
-   Migrate top-level READMEs to operational context

# ## Phase 2: Content Migration (Weeks 3-8)

-   Reclassify operational how-to docs
-   Consolidate reference documentation sections
-   Create explanation docs from existing architecture docs

# ## Phase 3: Content Enhancement (Weeks 9-12)

-   Write missing operational how-to guides
-   Standardize all reference document formats
-   Complete explanation sections for key operational concepts

# ## Phase 4: Integration & Validation (Weeks 13-16)

-   Implement operational focus validation
-   Create contribution guidelines for operational docs
-   Launch with operational team testing

# # Content Quality Standards (Operations-Focused)

# ## How-to Guide Standards (Primary Focus)

-   **Operational tasks**: Concrete operational outcomes like "deploy
    multi-node cluster"
-   **Assumed knowledge**: Team knows Fluxibri internals - focus on
    configuration and operations
-   **Practical operations**: Real commands, config files, monitoring
    procedures
-   **Troubleshooting integrated**: Each guide includes common
    operational issues and fixes

# ## Reference Specifications (Core Focus)

-   **Complete operational coverage**: Everything needed for daily
    operations
-   **Configuration-first**: Environment variables, config files, CLI
    options
-   **Maintenance-ready**: Easy to update as operational procedures
    change
-   **Cross-referenced**: Link between related operational procedures

# ## Explanation Criteria (Deep Understanding)

-   **Operational mental models**: How system behaves under different
    operational conditions
-   **Configuration impact**: Why certain settings affect
    performance/scalability
-   **Troubleshooting frameworks**: Understanding root causes of
    operational issues
-   **Architecture for operations**: How components interact during real
    operations

# # User Context Navigation (Operations Priorities)

# ## Operations Teams Landing Paths

**For Operations/DevOps:** - How-to: "Deploy multi-zone Fluxibri cluster
with monitoring" - Reference: "All config variables for production
environments" - Explanation: "How the energy-aware scheduler responds to
load patterns"

**For Integration Specialists:** - How-to: "Add custom LLM backend to
Fluxibri orchestrator" - Reference: "Backend adapter interface
specifications" - Explanation: "How multi-backend routing decisions are
made"

**For Platform Engineers:** - How-to: "Scale Warp-Core index to handle
1M+ vectors" - Reference: "Memory usage specs for all worker types" -
Explanation: "Vector storage partitioning strategies and trade-offs"

# # Migration Strategy

# ## Document Classification Matrix

  ---------------------------------------------------------------------------------
  Document Category Current Location  Diátaxis Target            Migration Priority
  ----------------- ----------------- -------------------------- ------------------
  Quickstart guides various           tutorials                  High

  Setup             guides/           how-to/setup               High
  instructions                                                   

  API documentation reference/        reference/api              High

  Configuration     guides/           how-to/deploy              Medium
  guides                                                         

  Architecture docs architecture/     explanation/architecture   Medium

  Performance       performance/      explanation/performance    Low
  analysis                                                       

  Bug reports/fixes various           archive or                 Low
                                      how-to/troubleshoot        
  ---------------------------------------------------------------------------------

# ## URL Preservation Strategy

Use redirects and cross-references to maintain backward compatibility
while transitioning users to the new structure.

# # Success Metrics

-   **User satisfaction**: Reduced support tickets about documentation
-   **Completion rates**: Higher proportion of users successfully
    completing tasks
-   **Maintenance cost**: Fewer documentation update conflicts
-   **SEO improvement**: Better search result positioning for common
    tasks
-   **Contributor engagement**: Easier contribution process with clearer
    expectations

# # Implementation Timeline

# ## Week 1-2: Foundation

-   [ ] Directory structure creation
-   [ ] Navigation template development
-   [ ] Frontmatter standardization
-   [ ] Migration checklist creation

# ## Week 3-6: Core Migration

-   [ ] High-priority document migration (tutorials, setup guides)
-   [ ] Landing page content creation
-   [ ] Cross-reference updates
-   [ ] Technical reference reorganization

# ## Week 7-10: Enhancement

-   [ ] Missing tutorial creation for user contexts
-   [ ] Comprehensive how-to guide development
-   [ ] Explanation section population
-   [ ] Advanced search and navigation features

# ## Week 11-12: Polish & Launch

-   [ ] User testing and feedback integration
-   [ ] Contributor documentation preparation
-   [ ] CI/CD pipeline updates for documentation
-   [ ] Official launch with migration guides

# # Conclusion

This Diátaxis strategy will transform Fluxibri documentation from a
technically-organized but user-unfriendly structure into a
user-context-first documentation ecosystem that serves the existing user
base more effectively while setting the foundation for easier
maintenance and future expansion.

The phased approach ensures minimal disruption while maximizing
long-term benefits for both users and contributors.
