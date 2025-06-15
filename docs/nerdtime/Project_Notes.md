---
title: Project Notes
summary: Research references for the Nerdtime cross-compilation article.
updated: 2025-07-03
---

These notes track external sources about cross-compilation and CGo bindings.

- **xgo README** highlights that cross-compiling Go projects with CGO requires platform headers and can be tricky: «f75ae1†L1-L30»
- **go-llama.cpp README** explains that heavy work stays in C/C++ for performance: «f456ff†L7-L14»
- **Go wiki on WindowsCrossCompiling** states `cgo` is disabled without a cross compiler: «0ff8ce†L1-L30»
- **Docker Buildx README** details the `--platform` flag for building multi-platform images: «f14aeb†L1-L17»
- **Mistral inference README** describes minimal code to run Mistral models: «fa2db1†L6-L18»

The README mainly covers generic CGO apps and doesn't tackle large C++ libraries for AI. The Nerdtime article adds that missing piece.
