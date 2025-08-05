---
title: Texture Conversion
summary: Convert static textures to KTX2 with automatic flag detection.
updated: 2025-08-05
---

*A quick flutter guides us to the right compressor.*

The `scripts/convert-static-textures.mjs` helper wraps `toktx` so static PNG images become KTX2 assets. It probes `toktx --version` at runtime and switches between the modern `--zcmp` flag and the legacy `--zstd` option when older binaries are detected.

```bash
node scripts/convert-static-textures.mjs input.png output.ktx2
```

**Takeaway:** the script keeps texture compression humming across tool versions.
