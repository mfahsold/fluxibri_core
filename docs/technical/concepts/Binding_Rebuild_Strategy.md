---
title: Binding Rebuild Strategy
summary: How to handle go-llama.cpp updates without breaking local builds.
updated: 2026-07-07
---

A curious hummingbird sometimes finds the branch it rests on has changed beneath its feet.

This note outlines a simple approach to keep the C++ bindings in sync when upstream llama.cpp introduces API updates.

## Usage

Run `scripts/rebuild_binding.sh` whenever Go complains about missing llama symbols.
The helper pulls the submodule at the pinned revision and regenerates `libbinding.a`.

```bash
$ bash scripts/rebuild_binding.sh
```

## Takeaway

Pin the submodule to a tested revision and provide a one-touch script to regenerate `libbinding.a`. Contributors can run `rebuild_binding.sh` whenever CGO errors arise.
