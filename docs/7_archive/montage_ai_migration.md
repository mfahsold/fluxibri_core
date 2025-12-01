---
title: "Media Worker Migration to montage-ai"
summary: Notes and next steps after extracting the Fluxibri media worker into the standalone montage-ai repository
updated: 2025-12-01
---

# Media Worker → montage-ai Migration

The media worker / Fluxibri Video Editor was extracted from this repository on 2025-12-01 and now lives in the standalone `montage-ai` repo.

## Where the code lives now
- Active development: `montage-ai` (local path: `/home/matthias/montage-ai`, repo root).  
- Archived snapshot here: `archive/cmd/media-worker/` plus `archive/scripts/run_media_worker.sh`.  
- Legacy integration plan retained as `docs/7_archive/Media_Worker_Integration_Plan.md`.

## Impact on Fluxibri cluster
- Remove/disable media-worker services in Fluxibri Compose/K3s stacks; use montage-ai images/manifests instead.
- For n8n/Open WebUI triggers: repoint webhook/queue targets to the montage-ai deployment endpoints.
- Registry tags: use montage-ai build pipeline; avoid `latest` in Fluxibri `.env`.

## Suggested next steps
1. Publish montage-ai container images with commit-based tags; update internal registry docs.
2. Provide a slim adapter in Fluxibri (optional) that just forwards media jobs to montage-ai’s API.
3. Add a deprecation notice to any remaining Fluxibri user-facing docs that mention “Media Worker”.
4. Run a smoke test: montage-ai K3s overlay (dev) + n8n webhook → verify cut + OTIO export.
5. Track work in a dedicated ticket/epic for media pipeline (owner: video team).

## Files archived in this repo
- Code: `archive/cmd/media-worker/`
- Run script: `archive/scripts/run_media_worker.sh`
- Integration plan: `docs/7_archive/Media_Worker_Integration_Plan.md`
