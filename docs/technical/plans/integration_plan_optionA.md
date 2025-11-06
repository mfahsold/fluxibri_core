# Integration Plan --- Option A (AGPL Core + PolyForm-Noncommercial Integrations)

This document summarizes the actionable integration plan you provided.

# # High-level

-   Core: `fluxibri-core` (public, AGPL-3.0-or-later)
-   Integrations: `fluxi-integrations` (source-available,
    PolyForm-Noncommercial-1.0.0)

# # Immediate actions

1.  Add license files and REUSE metadata. Ensure SPDX short-ids in
    files.
2.  Add README skeletons and contributing guidance for both repos.
3.  Add GitHub Actions skeletons for build/test/SBOM/signing/publish.

# # CI / Release

-   Changesets for monorepo versioning in `fluxi-integrations`.
-   GitHub OIDC for publishing to GitHub Packages/npm.
-   Syft/Syft or Syft to produce CycloneDX SBOMs attached to releases.
-   Cosign (Sigstore) for image signing and attestations.

# # Licensing & Governance

-   DCO for core contributor flow.
-   SPDX headers for machine-readable compliance.
-   PolyForm license for product-layer; AGPL for core.

# # Next steps

-   Add README & LICENSE skeletons in both repos.
-   Provide a minimal JWS License Verifier snippet for `ui-lib`.
-   Add Changesets config and a CI workflow skeleton.

(See original plan for full details, references and questions for deep
research.)
---
title: "Integration Plan Option A"
summary: Outline of the Option A integration approach and decision points.
updated: 2025-10-30
---
