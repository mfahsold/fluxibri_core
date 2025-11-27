# ADR-001: Adopt a Modern Docs-as-Code Strategy

**Date**: 2025-11-06

**Status**: Proposed

## Context

The project's documentation is currently disorganized, with a mix of guides, status updates, and reference material scattered across the repository. A refactoring effort is underway to apply KISS and DRY principles. This ADR formalizes the high-level strategy and tooling for this effort.

## Decision

We will adopt a comprehensive "Docs-as-Code" strategy based on the following pillars:

1.  **Structure with Diátaxis Framework**: All documentation will be organized into four categories: Tutorials, How-To Guides, Reference, and Explanation. This provides a clear mental model for both contributors and consumers.

2.  **Generate a Static Site with MkDocs**: We will leverage the existing `mkdocs.yml` to build a professional, searchable documentation website. The source of truth will remain the Markdown files in the `docs/` directory.

3.  **Automate API Documentation**: The manually maintained `API_REFERENCE.md` will be replaced. We will implement a workflow to automatically generate our API reference from OpenAPI specifications, which can be derived from our Go source code annotations.

4.  **Standardize on Mermaid.js for Diagrams**: All new and existing architecture diagrams will be converted to Mermaid.js syntax. This allows diagrams to be version-controlled and updated as text, ensuring they do not become stale.

5.  **Centralize Contribution Guidelines**: A `CONTRIBUTING.md` will be created to guide developers on how to set up their environment, run tests, and contribute to both code and documentation.

## Consequences

- **Positive**:
    - Documentation will be significantly more accessible, navigable, and professional.
    - The maintenance burden will be reduced by automating API documentation.
    - Architectural diagrams will remain up-to-date.
    - A clear structure will make it easier for new contributors to find information.
- **Negative**:
    - There is an initial setup cost to configure the MkDocs build and the API generation workflow.
    - Contributors may need to learn basic Mermaid.js syntax.

This strategy aligns with modern best practices and will provide a solid foundation for the project's long-term maintainability.
