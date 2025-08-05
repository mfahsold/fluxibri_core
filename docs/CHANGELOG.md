# Changelog

*Feathered scribes track each shimmer of progress.*

All notable changes to this project will be documented in this file.

## Unreleased

- Removed outdated KTX-Software installers from `static/assets`. Install `toktx` from the official repository instead.
- `PxlDynamicFX.svelte` now respects `prefers-reduced-motion` and skips the shader worker.
- `PxlDynamicFX.svelte` falls back to a static image when WebGL is unavailable.
- Removed `GuestbookOpenButton` UI element.
- Replaced the Three.js Ko‑Fi crystal with a simple text button.
- Textures are loaded from the generated manifest; hardcoded `wood_01.webp` removed.
- Removed obsolete `src/lib/utils/devLogger.ts`; manifest loader now logs via `$lib/devLogger`.
- Added `depcheck` as a dev dependency and prevented npx from auto-installing it in CI.
- Added simplex noise displacement with `u_noiseAmp` uniform for subtle vertex depth jitter.

