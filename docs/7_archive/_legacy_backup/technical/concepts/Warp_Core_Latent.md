# # Overview

Fluxibri now emits a canonical latent panel snapshot whenever the
context builder constructs a Warp Core index. The snapshot captures the
corpus-level latent vector, statistical metadata, and GPU energy hints
required by the Latent Reasoner.

# # Schema

Snapshots are stored as JSON (`*.latent.json`) adjacent to the existing
`warp.gob` metadata. Each file serialises a `PanelSnapshot` structure
with these fields:

  -----------------------------------------------------------------------
  Field                   Type                    Description
  ----------------------- ----------------------- -----------------------
  `version`               string                  Schema version
                                                  (`v1alpha1`).

  `encoding`              string                  Vector encoding
                                                  (`dense_fp32`).

  `vector`                array`<float>`{=html}   Centroid vector derived
                                                  from the session panel.

  `mean`                  array`<float>`{=html}   Per-dimension mean
                                                  across panel vectors.

  `stddev`                array`<float>`{=html}   Unbiased standard
                                                  deviation per
                                                  dimension.

  `vector_norm`           float                   L2 norm of `vector`.

  `energy_mj`             float                   Estimated energy
                                                  expenditure in
                                                  millijoules
                                                  (best-effort, vendor
                                                  specific).

  `provider`              string                  Energy provider hint
                                                  (`adreno`, `nvidia`,
                                                  `amd`, `cpu`).

  `generated_at`          RFC3339 timestamp       Snapshot creation time
                                                  (UTC).

  `checksum`              string                  SHA-256 checksum
                                                  covering vector and
                                                  statistics.
  -----------------------------------------------------------------------

# # Migration Plan

# ## Producer Changes

-   `cmd/context_builder` aggregates the embeddings used for the Warp
    build into an in-memory `LatentPanel` and emits the new snapshot
    file.
-   `scripts/bootstrap/quickstart.sh` ensures GPU telemetry tooling
    (NVIDIA/AMD) is available when installing prerequisites so energy
    tracking stays consistent across environments.

# ## Consumer Changes (Pending)

1.  `pkg/latent` already exposes `PanelSnapshot` helpers; orchestrator
    and workers will be updated to consume the JSON artefact during
    session bootstrapping.
2.  Warp hydration logic will accept both the legacy `msgpack` panel
    dump and the new JSON snapshot; checksum mismatches will raise
    structured warnings instead of silently continuing.
3.  Latent Reasoner metrics (`latent_panel_norm`,
    `latent_panel_entropy`) will use the snapshot payload when
    available, falling back to runtime computation otherwise.

# ## Backward Compatibility

-   Existing deployments without `*.latent.json` continue to operate;
    the orchestrator simply recomputes statistics in memory.
-   Snapshot versioning (`v1alpha1`) allows incremental schema
    evolution. New readers must validate the checksum before use.
-   Incremental context-builder runs ignore the snapshot file,
    preventing unnecessary rebuilds.

# ## Operational Notes

-   Energy estimation currently supports NVIDIA GPUs via `nvidia-smi`;
    other providers default to `0` millijoules until vendor tooling is
    integrated.
-   Adreno systems rely on KGSL sysfs counters, which require no
    additional packages.

# # Next Steps

-   Extend the Latent Reasoner to load snapshot data during session
    initialisation.
-   Integrate ROCm/Adreno energy estimators and expose richer telemetry
    via Prometheus.
-   Provide a CLI utility to validate snapshots and visualise panel
    statistics for debugging.
