---
title: Raspberry Pi LlamaCPP Build (moved)
summary: This guide moved; see the LlamaCPP Setup Raspberry Pi notes.
updated: 2025-09-04
---

> This document has been consolidated. See LlamaCPP Setup → Raspberry Pi build notes:
> `docs/technical/guides/LlamaCPP_Setup.md#raspberry-pi-build-notes`

The page remains as an index entry so existing links keep working.

Takeaway: Follow the canonical LlamaCPP Setup guide for up-to-date Raspberry Pi instructions.

Die erzeugten Bibliotheken liegen unter `third_party/llama.cpp/build/amd64`. Um Fluxibri statisch für x86_64 zu kompilieren:

```bash
export PKG_CONFIG_PATH="~/fluxibri_core/third_party/llama.cpp/build/amd64/install/lib/pkgconfig:$PKG_CONFIG_PATH"
GOARCH=amd64 go build ./cmd/fluxibri
```

Danach lassen sich auch Docker-Images bauen:
fluxibri build -p linux/amd64
## Takeaway

*Mit ruhigem Flügelschlag lassen sich die Llama-Bibliotheken unter ARM64 stabil bauen. Eine saubere Umgebung und der richtige `PKG_CONFIG_PATH` sichern den Erfolg.*
