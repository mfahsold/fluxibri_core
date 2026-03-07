---
title: "Fonts Asset Reference"
summary: "Reference for locally served Noto WOFF2 fonts used by the documentation site."
updated: 2026-01-09
---

This folder hosts the locally served Noto fonts in WOFF2 format.

- Families: Noto Sans (UI/body), Noto Serif Display (H1--H3), Noto Sans Mono (code).
- License: Noto fonts are licensed under the SIL Open Font License (OFL). See [notofonts](https://github.com/notofonts) for details.
- Generation: Run `scripts/bootstrap/get_fonts.sh` to download WOFF2 files and write `docs/assets/css/fonts.css` with `@font-face` rules pointing to these files.

The docs CSS (`docs/assets/css/custom.css`) prefers the Local families
first and falls back gracefully to system fonts if the local files are
missing.
